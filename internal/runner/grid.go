package runner

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/herdr"
)

// maxWallSlots caps the ephemeral agent panes a run opens at once. Further
// concurrent agents keep running as hidden sub-agents.
const maxWallSlots = 6

// releaseTimeout bounds the cleanup Release runs when a role is stopped.
const releaseTimeout = 5 * time.Second

// Grid is the run's shared, locked pane table. Lanes call Show to open a pane
// for an active agent and Hide to close it when the turn ends; Grid calls
// herdr-app.
type Grid struct {
	mu          sync.Mutex
	wall        Wall
	shown       map[string]string
	disabled    bool
	app         *appClient
	hc          *coreClient
	opts        WallOptions
	runTerminal string
	save        func(Wall) error
}

// NewGrid builds a shared Grid around an opened Wall. save persists updated
// open panes to the run record when non-nil.
func NewGrid(wall Wall, opts WallOptions, save func(Wall) error) *Grid {
	hc := &coreClient{command: execHC}
	if opts.CoreCommand != nil {
		hc.command = opts.CoreCommand
	}
	app := &appClient{command: execHerdrApp}
	if opts.AppCommand != nil {
		app.command = opts.AppCommand
	}
	terminal := opts.Terminal
	if terminal == "" {
		terminal = herdr.Detect(opts.Environ).Terminal
	}
	return &Grid{
		wall:        cloneWall(wall),
		shown:       map[string]string{},
		app:         app,
		hc:          hc,
		opts:        opts,
		runTerminal: terminal,
		save:        save,
	}
}

// Wall returns a snapshot of the grid's current Wall record.
func (g *Grid) Wall() Wall {
	if g == nil {
		return Wall{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return cloneWall(g.wall)
}

// Show opens a pane for role when it has none, swaps the agent shown in an
// existing pane, or returns early when the same agent is already visible.
// The first pane splits the run pane to the right; concurrent panes stack under
// the last open one. Beyond maxWallSlots, agents stay hidden.
func (g *Grid) Show(ctx context.Context, role, terminal string) error {
	if g == nil || role == "" || terminal == "" {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disabled {
		return nil
	}
	if idx := g.slotIndexLocked(role); idx >= 0 {
		if g.shown[role] == terminal {
			return nil
		}
		return g.swapLocked(ctx, idx, role, terminal)
	}
	if len(g.wall.Slots) >= maxWallSlots {
		return nil
	}
	return g.openLocked(ctx, role, terminal)
}

// Hide detaches role's live agent from its pane and closes the ephemeral
// placeholder pane. The agent keeps running as a hidden sub-agent, so a worker
// conversation survives between turns and fix rounds.
func (g *Grid) Hide(ctx context.Context, role string) {
	if g == nil || role == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	idx := g.slotIndexLocked(role)
	if idx < 0 {
		delete(g.shown, role)
		return
	}
	g.hideLocked(ctx, idx)
}

// Release hides role's pane. The caller has already stopped the agent, so the
// pane closes without leaving a hidden terminal behind.
func (g *Grid) Release(role string) {
	if g == nil || role == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), releaseTimeout)
	defer cancel()
	g.Hide(ctx, role)
}

// Close hides every pane still open when a run finishes cleanly.
func (g *Grid) Close(ctx context.Context) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disabled {
		return
	}
	for len(g.wall.Slots) > 0 {
		g.hideLocked(ctx, len(g.wall.Slots)-1)
	}
}

// openLocked splits a new placeholder pane for role and shows terminal in it.
func (g *Grid) openLocked(ctx context.Context, role, terminal string) error {
	anchor, direction, err := g.anchorLocked()
	if err != nil {
		return err
	}

	// Read the focus terminal.show is about to steal. A failure skips the
	// placement rather than moving the person's view with no way back.
	prior, err := g.app.snapshot(ctx)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return fmt.Errorf("read window focus: %w", err)
	}

	idx := len(g.wall.Slots)
	res, err := g.app.splitPane(ctx, anchor, direction, slotArgv(idx))
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
			return fmt.Errorf("open wall pane for %s: %w", role, err)
		}
		res, err = g.retrySplitLocked(ctx, anchor, direction, idx, err)
		if err != nil {
			return fmt.Errorf("open wall pane for %s: %w", role, err)
		}
	}
	if err := labelSlot(ctx, g.hc, res.Terminal, g.opts); err != nil {
		cleanupTerminals(ctx, g.hc, []string{res.Terminal})
		return fmt.Errorf("label wall pane for %s: %w", role, err)
	}
	target := focusSnapshot{Space: g.wall.Space, Tab: g.wall.Tab, Pane: res.Pane}
	if err := g.app.showTerminal(ctx, terminal, res.Pane); err != nil {
		cleanupTerminals(ctx, g.hc, []string{res.Terminal})
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return fmt.Errorf("show %s in wall pane: %w", role, err)
	}
	g.wall.Slots = append(g.wall.Slots, Slot{
		Role:     role,
		Pane:     res.Pane,
		Terminal: res.Terminal,
	})
	g.shown[role] = terminal
	var saveErr error
	if g.save != nil {
		saveErr = g.save(cloneWall(g.wall))
	}
	restoreErr := g.app.restoreFocus(ctx, prior, target)
	if saveErr != nil {
		return saveErr
	}
	return restoreErr
}

// retrySplitLocked re-locates the run pane once when its saved id is stale and
// repeats the first split. Concurrent panes anchor on a live slot, so they do
// not re-locate the run pane.
func (g *Grid) retrySplitLocked(
	ctx context.Context,
	anchor, direction string,
	idx int,
	splitErr error,
) (paneSplitResult, error) {
	if len(g.wall.Slots) > 0 || g.runTerminal == "" {
		return paneSplitResult{}, splitErr
	}
	loc, err := locateRunPane(ctx, g.app, g.runTerminal)
	if err != nil || loc.Pane == "" || loc.Pane == anchor {
		return paneSplitResult{}, splitErr
	}
	g.wall.Space = loc.Space
	g.wall.Tab = loc.Tab
	g.wall.RunPane = loc.Pane
	res, err := g.app.splitPane(ctx, loc.Pane, direction, slotArgv(idx))
	if err != nil {
		return paneSplitResult{}, err
	}
	return res, nil
}

// swapLocked shows a new terminal in an existing role pane.
func (g *Grid) swapLocked(ctx context.Context, idx int, role, terminal string) error {
	prior, err := g.app.snapshot(ctx)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return fmt.Errorf("read window focus: %w", err)
	}
	slot := g.wall.Slots[idx]
	if err := g.app.showTerminal(ctx, terminal, slot.Pane); err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return fmt.Errorf("show %s in wall pane: %w", role, err)
	}
	g.shown[role] = terminal
	target := focusSnapshot{Space: g.wall.Space, Tab: g.wall.Tab, Pane: slot.Pane}
	return g.app.restoreFocus(ctx, prior, target)
}

// hideLocked detaches the pane's live agent and closes only its ephemeral
// placeholder terminal, then drops the pane from the grid record.
func (g *Grid) hideLocked(ctx context.Context, idx int) {
	if idx < 0 || idx >= len(g.wall.Slots) {
		return
	}
	slot := g.wall.Slots[idx]
	_ = g.app.unshowTerminal(ctx, slot.Pane)
	cleanupTerminals(ctx, g.hc, []string{slot.Terminal})
	g.wall.Slots = slices.Delete(g.wall.Slots, idx, idx+1)
	if slot.Role != "" {
		delete(g.shown, slot.Role)
	}
	if g.save != nil {
		_ = g.save(cloneWall(g.wall))
	}
}

// anchorLocked picks the pane and direction a new agent pane splits from.
func (g *Grid) anchorLocked() (pane, direction string, err error) {
	for _, slot := range slices.Backward(g.wall.Slots) {
		if slot.Pane != "" {
			return slot.Pane, "down", nil
		}
	}
	if g.wall.RunPane != "" {
		return g.wall.RunPane, "right", nil
	}
	return "", "", errors.New("wall has no run pane to split")
}

func (g *Grid) slotIndexLocked(role string) int {
	if role == "" {
		return -1
	}
	for i, slot := range g.wall.Slots {
		if slot.Role == role {
			return i
		}
	}
	return -1
}

func (g *Grid) disableLocked() {
	g.disabled = true
	g.wall.Slots = nil
	g.shown = map[string]string{}
	if g.save != nil {
		_ = g.save(cloneWall(g.wall))
	}
}

func cloneWall(w Wall) Wall {
	return Wall{
		Space:   w.Space,
		Tab:     w.Tab,
		RunTab:  w.RunTab,
		RunPane: w.RunPane,
		Slots:   slices.Clone(w.Slots),
	}
}
