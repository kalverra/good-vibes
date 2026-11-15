package runner

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"
)

// Grid is the run's shared, locked slot table. Lanes call Show to place an
// agent's terminal in its role's reserved pane; Grid calls herdr-app.
type Grid struct {
	mu       sync.Mutex
	wall     Wall
	shown    map[string]string
	disabled bool
	app      *appClient
	hc       *coreClient
	opts     WallOptions
	save     func(Wall) error
}

// NewGrid builds a shared Grid around an opened Wall. save persists updated
// slot claims to the run record when non-nil.
func NewGrid(wall Wall, opts WallOptions, save func(Wall) error) *Grid {
	hc := &coreClient{command: execHC}
	if opts.CoreCommand != nil {
		hc.command = opts.CoreCommand
	}
	app := &appClient{command: execHerdrApp}
	if opts.AppCommand != nil {
		app.command = opts.AppCommand
	}
	return &Grid{
		wall:  cloneWall(wall),
		shown: map[string]string{},
		app:   app,
		hc:    hc,
		opts:  opts,
		save:  save,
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

// Show displays terminal in role's slot. It reuses role's existing slot, claims
// the lowest-index free slot, or splits the last slot down if all slots are
// taken. Repeat calls for the same role and terminal are skipped by the memo.
// If a slot's pane was closed, Show rebuilds it from a live neighbor; if no
// slot is live or herdr-app is missing, Show disables the grid and returns the
// error so the caller warns once and falls back to sub-agents.
func (g *Grid) Show(ctx context.Context, role, terminal string) error {
	if g == nil || role == "" || terminal == "" {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disabled || len(g.wall.Slots) == 0 {
		return nil
	}
	if g.shown[role] == terminal {
		return nil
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

	idx, claimed, grew, err := g.findOrClaimSlotLocked(ctx, role)
	if err != nil {
		return err
	}

	rebuilt := false
	if g.wall.Slots[idx].Pane == "" {
		if err := g.rebuildSlotLocked(ctx, idx); err != nil {
			if !g.disabled {
				g.rollbackClaimLocked(idx, claimed, grew)
			}
			return err
		}
		rebuilt = true
	}

	if err := g.app.showTerminal(ctx, terminal, g.wall.Slots[idx].Pane); err != nil {
		if rebuilt {
			if errors.Is(err, exec.ErrNotFound) {
				g.disableLocked()
			} else {
				g.rollbackClaimLocked(idx, claimed, true)
			}
			return err
		}
		recovered, recErr := g.recoverSlotLocked(ctx, idx, err)
		if recErr != nil {
			if !g.disabled {
				g.rollbackClaimLocked(idx, claimed, grew)
			}
			return recErr
		}
		if !recovered {
			g.rollbackClaimLocked(idx, claimed, grew)
			return err
		}
		rebuilt = true
		if showErr := g.app.showTerminal(ctx, terminal, g.wall.Slots[idx].Pane); showErr != nil {
			if errors.Is(showErr, exec.ErrNotFound) {
				g.disableLocked()
			} else {
				g.rollbackClaimLocked(idx, claimed, true)
			}
			return showErr
		}
	}

	// The agent is visible, so the claim stands even if the view cannot be
	// put back. Focus restoration is best effort and never disables the grid.
	target := focusSnapshot{
		Space: g.wall.Space,
		Tab:   g.wall.Tab,
		Pane:  g.wall.Slots[idx].Pane,
	}
	g.shown[role] = terminal
	var saveErr error
	if (claimed || rebuilt) && g.save != nil {
		saveErr = g.save(cloneWall(g.wall))
	}
	restoreErr := g.app.restoreFocus(ctx, prior, target)
	if saveErr != nil {
		return saveErr
	}
	return restoreErr
}

// Release frees role's slot and clears its Show memo. The caller has already
// stopped the agent, so the pane shows its placeholder again. Release is a
// no-op when the grid is nil or disabled.
func (g *Grid) Release(role string) {
	if g == nil || role == "" {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.disabled || len(g.wall.Slots) == 0 {
		return
	}
	delete(g.shown, role)
	changed := false
	for i := range g.wall.Slots {
		if g.wall.Slots[i].Role == role {
			g.wall.Slots[i].Role = ""
			changed = true
		}
	}
	if changed && g.save != nil {
		_ = g.save(cloneWall(g.wall))
	}
}

func (g *Grid) findOrClaimSlotLocked(ctx context.Context, role string) (idx int, claimed, grew bool, err error) {
	for i, s := range g.wall.Slots {
		if s.Role == role {
			return i, false, false, nil
		}
	}
	for i, s := range g.wall.Slots {
		if s.Role == "" {
			g.wall.Slots[i].Role = role
			return i, true, false, nil
		}
	}
	newIdx := len(g.wall.Slots)
	targetPane, dir := g.wall.Slots[newIdx-1].Pane, "down"
	if g.wall.RunTab {
		// A same-tab grid grows down its first column and then starts the
		// second column at the top, so it keeps the run pane on its left.
		targetPane, dir = liveNeighbor(g.wall.Slots, newIdx, runTabShape(newIdx+1))
	}
	if targetPane == "" {
		targetPane, dir = liveNeighbor(g.wall.Slots, newIdx, wallShape(g.wall.RunTab, len(g.wall.Slots)))
	}
	if targetPane == "" {
		g.disableLocked()
		return -1, false, false, errors.New("wall tab closed (no live slots)")
	}
	res, err := g.app.splitPane(ctx, targetPane, dir, slotArgv(newIdx))
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return -1, false, false, fmt.Errorf("grow wall grid for %s: %w", role, err)
	}
	if err := labelSlot(ctx, g.hc, res.Terminal, g.opts); err != nil {
		cleanupTerminals(ctx, g.hc, []string{res.Terminal})
		return -1, false, false, fmt.Errorf("label grown wall slot %d: %w", newIdx, err)
	}
	g.wall.Slots = append(g.wall.Slots, Slot{
		Role:     role,
		Pane:     res.Pane,
		Terminal: res.Terminal,
	})
	return newIdx, true, true, nil
}

func (g *Grid) recoverSlotLocked(ctx context.Context, idx int, showErr error) (bool, error) {
	if errors.Is(showErr, exec.ErrNotFound) {
		g.disableLocked()
		return false, showErr
	}
	ls, lsErr := g.app.ls(ctx)
	if lsErr != nil {
		g.disableLocked()
		return false, showErr
	}
	livePanes := make(map[string]bool)
	for _, sp := range ls.Spaces {
		for _, tb := range sp.Tabs {
			for _, term := range tb.Terminals {
				if term.Pane != "" {
					livePanes[term.Pane] = true
				}
			}
		}
	}
	if livePanes[g.wall.Slots[idx].Pane] {
		return false, nil
	}
	for i, s := range g.wall.Slots {
		if s.Pane != "" && !livePanes[s.Pane] {
			g.wall.Slots[i].Pane = ""
			g.wall.Slots[i].Terminal = ""
			if s.Role != "" {
				delete(g.shown, s.Role)
			}
		}
	}
	if err := g.rebuildSlotLocked(ctx, idx); err != nil {
		if g.disabled && showErr != nil {
			return false, fmt.Errorf("%w: %w", err, showErr)
		}
		return false, err
	}
	return true, nil
}

func (g *Grid) rebuildSlotLocked(ctx context.Context, idx int) error {
	neighborPane, dir := liveNeighbor(
		g.wall.Slots,
		idx,
		wallShape(g.wall.RunTab, len(g.wall.Slots)),
	)
	if neighborPane == "" {
		g.disableLocked()
		return errors.New("wall tab closed (no live slots)")
	}
	res, err := g.app.splitPane(ctx, neighborPane, dir, slotArgv(idx))
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) {
			g.disableLocked()
		}
		return fmt.Errorf("rebuild wall slot %d: %w", idx, err)
	}
	if err := labelSlot(ctx, g.hc, res.Terminal, g.opts); err != nil {
		cleanupTerminals(ctx, g.hc, []string{res.Terminal})
		return fmt.Errorf("label rebuilt wall slot %d: %w", idx, err)
	}
	g.wall.Slots[idx].Pane = res.Pane
	g.wall.Slots[idx].Terminal = res.Terminal
	return nil
}

func (g *Grid) rollbackClaimLocked(idx int, claimed, modified bool) {
	if claimed && idx < len(g.wall.Slots) {
		g.wall.Slots[idx].Role = ""
	}
	if modified && g.save != nil {
		_ = g.save(cloneWall(g.wall))
	}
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
		Space:  w.Space,
		Tab:    w.Tab,
		RunTab: w.RunTab,
		Slots:  slices.Clone(w.Slots),
	}
}
