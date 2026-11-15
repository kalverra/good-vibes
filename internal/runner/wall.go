package runner

// The run wall relies on Herdr behavior checked by hand on 2026-11-13 against
// hc 0.1.21 and herdr-app 0.1.15:
//
//   - `hc run --bg` with herdr.space and herdr.tab labels opens an unnamed
//     space and tab at the cwd without stealing focus. Only an older
//     separate-space wall used this; a new grid splits the run pane.
//   - `herdr-app do pane.split` with explicit pane, direction, and argv splits
//     the target pane without stealing focus and returns JSON `{"pane", "terminal"}`.
//   - `hc run --bg` without herdr.* labels starts a plain sub-agent.
//   - `herdr-app do terminal.show` returns `{"ok": true}` and shows the
//     sub-agent in the slot's pane, but steals focus to the target space, tab,
//     and pane (`herdr-app ls` still reports the placeholder terminal). A show
//     snapshots `herdr-app status` first and restores the person's focus after.
//   - `herdr-app status` reports the selected `space` and `tab` plus
//     `focused_pane`, and `space.select`, `tab.select`, and `pane.focus` take
//     ids back to it without another show.
//   - Showing a second live sub-agent into the same slot swaps cleanly;
//     killing both (`hc kill` + `hc rm`) leaves the placeholder terminal live
//     and reverts the pane back to it.
//   - Three same-direction splits (`right` twice) come out halved (1/2, 1/4,
//     1/4: 204, 100, 100 cols), not equal, so shape(n) caps rows at 2 columns.
//
// A desktop-app wall now lives in the run terminal's own tab, beside its pane.
// A saved wall without RunTab is the older separate worktree space, which keeps
// its layout and panel behavior.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/herdr"
)

const (
	// defaultWallSlots is used when WallOptions.Slots is unset.
	defaultWallSlots = 4
	// maxWallSlots caps the grid size.
	maxWallSlots = 6
)

// Wall is the Herdr space, tab, and slot grid a run shows its agents in.
//
// RunTab means the slots share the run terminal's tab, beside its pane. Its
// zero value keeps every older record's meaning: a separate worktree space
// that the panel owns.
type Wall struct {
	Space  string `json:"space"`
	Tab    string `json:"tab"`
	RunTab bool   `json:"run_tab,omitempty"`
	Slots  []Slot `json:"slots,omitempty"`
}

// Slot is one reserved pane. Role is the lane role it shows, with its team
// suffix. Pane and Terminal are the pane id and the placeholder's address.
type Slot struct {
	Role     string `json:"role,omitempty"`
	Pane     string `json:"pane"`
	Terminal string `json:"terminal"`
}

// WallOptions configures the run's wall.
type WallOptions struct {
	// Worktree is the run worktree. It is required, and placeholders and agents
	// pick up the folder from the run tab they split from.
	Worktree string
	// RunID identifies the run in terminal labels.
	RunID string
	// Change is the change slug. It labels every placeholder.
	Change string
	// Slots is the number of grid slots to create. Zero defaults to 4; values
	// above 6 are capped at 6.
	Slots int
	// Terminal is the run terminal's address (HC_TERMINAL_ID). A new grid
	// splits this terminal's pane. Empty derives it from Environ.
	Terminal string
	// Environ supplies the Herdr variables. The wall opens only in the desktop
	// app, never the legacy multiplexer or a plain terminal.
	Environ []string
	// CoreCommand runs one hc invocation and returns both streams. Nil execs
	// the hc binary. Tests inject a fake.
	CoreCommand hcCommand
	// AppCommand runs one herdr-app invocation and returns both streams. Nil
	// execs the herdr-app binary. Tests inject a fake.
	AppCommand herdrAppCommand
}

// herdrAppCommand runs one herdr-app invocation.
type herdrAppCommand func(ctx context.Context, args ...string) (stdout, stderr []byte, err error)

// appClient is the herdr-app CLI surface this package uses.
type appClient struct {
	command herdrAppCommand
}

type appError struct {
	Error string `json:"error"`
}

type appLS struct {
	Spaces []appSpace `json:"spaces"`
}

type appSpace struct {
	ID   string   `json:"id"`
	Tabs []appTab `json:"tabs"`
}

type appTab struct {
	ID        string        `json:"id"`
	Terminals []appTerminal `json:"terminals"`
}

type appTerminal struct {
	Terminal string `json:"terminal"`
	Pane     string `json:"pane"`
}

type paneSplitResult struct {
	Pane     string `json:"pane"`
	Terminal string `json:"terminal"`
}

// appStatus is the part of `herdr-app status` a placement restores.
type appStatus struct {
	Space string `json:"space"`
	Tab   string `json:"tab"`
	Pane  string `json:"focused_pane"`
}

// focusSnapshot is the window focus to put back after terminal.show steals it.
type focusSnapshot struct {
	Space string
	Tab   string
	Pane  string
}

func execHerdrApp(ctx context.Context, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "herdr-app", args...) //nolint:gosec // fixed binary and constructed args
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

func (c *appClient) call(ctx context.Context, args ...string) ([]byte, error) {
	stdout, stderr, err := c.command(ctx, args...)
	if err == nil {
		return stdout, nil
	}
	for _, stream := range [][]byte{stdout, stderr} {
		var apiErr appError
		if len(stream) > 0 && json.Unmarshal(stream, &apiErr) == nil && apiErr.Error != "" {
			return nil, fmt.Errorf("herdr-app %s: %s", args[0], apiErr.Error)
		}
	}
	msg := strings.TrimSpace(string(stderr))
	if msg == "" {
		msg = strings.TrimSpace(string(stdout))
	}
	if msg != "" {
		return nil, fmt.Errorf("herdr-app %s: %s", args[0], msg)
	}
	return nil, fmt.Errorf("herdr-app %s: %w", args[0], err)
}

func (c *appClient) ls(ctx context.Context) (appLS, error) {
	data, err := c.call(ctx, "ls")
	if err != nil {
		return appLS{}, err
	}
	var out appLS
	if err := json.Unmarshal(data, &out); err != nil {
		return appLS{}, fmt.Errorf("decode herdr-app ls: %w", err)
	}
	return out, nil
}

func (c *appClient) do(ctx context.Context, command string, payload, out any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal herdr-app %s: %w", command, err)
	}
	data, err := c.call(ctx, "do", command, string(raw))
	if err != nil {
		return err
	}
	if out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode herdr-app %s: %w", command, err)
		}
	}
	return nil
}

func (c *appClient) splitPane(ctx context.Context, pane, direction string, argv []string) (paneSplitResult, error) {
	req := struct {
		Pane      string   `json:"pane"`
		Direction string   `json:"direction"`
		Argv      []string `json:"argv"`
	}{
		Pane:      pane,
		Direction: direction,
		Argv:      argv,
	}
	var res paneSplitResult
	if err := c.do(ctx, "pane.split", req, &res); err != nil {
		return paneSplitResult{}, err
	}
	if res.Pane == "" || res.Terminal == "" {
		return paneSplitResult{}, errors.New("herdr-app pane.split: missing pane or terminal in reply")
	}
	return res, nil
}

func (c *appClient) showTerminal(ctx context.Context, terminal, pane string) error {
	req := struct {
		Terminal string `json:"terminal"`
		Pane     string `json:"pane"`
	}{
		Terminal: terminal,
		Pane:     pane,
	}
	return c.do(ctx, "terminal.show", req, nil)
}

// status reads the window's selected space and tab plus its focused pane.
func (c *appClient) status(ctx context.Context) (appStatus, error) {
	data, err := c.call(ctx, "status")
	if err != nil {
		return appStatus{}, err
	}
	var state appStatus
	if err := json.Unmarshal(data, &state); err != nil {
		return appStatus{}, fmt.Errorf("decode herdr-app status: %w", err)
	}
	return state, nil
}

// snapshot records the focus a placement must put back.
func (c *appClient) snapshot(ctx context.Context) (focusSnapshot, error) {
	state, err := c.status(ctx)
	if err != nil {
		return focusSnapshot{}, err
	}
	return focusSnapshot(state), nil
}

// restoreFocus puts the prior selection back after terminal.show moved it to
// the target. It changes only fields that differ and stops at the first failed
// command, because a tab or pane restore needs its space selected first.
func (c *appClient) restoreFocus(ctx context.Context, prior, target focusSnapshot) error {
	if prior.Space != "" && prior.Space != target.Space {
		if err := c.do(ctx, "space.select", struct {
			ID string `json:"id"`
		}{ID: prior.Space}, nil); err != nil {
			return fmt.Errorf("restore focus to space %s: %w", prior.Space, err)
		}
	}
	if prior.Tab != "" && prior.Tab != target.Tab {
		if err := c.do(ctx, "tab.select", struct {
			ID string `json:"id"`
		}{ID: prior.Tab}, nil); err != nil {
			return fmt.Errorf("restore focus to tab %s: %w", prior.Tab, err)
		}
	}
	if prior.Pane != "" && prior.Pane != target.Pane {
		if err := c.do(ctx, "pane.focus", struct {
			Pane string `json:"pane"`
		}{Pane: prior.Pane}, nil); err != nil {
			return fmt.Errorf("restore focus to pane %s: %w", prior.Pane, err)
		}
	}
	return nil
}

// shape maps a slot count to row widths, capped at two columns per row because
// three same-direction splits halve (1/2, 1/4, 1/4) in Herdr.
func shape(n int) []int {
	if n <= 0 {
		return nil
	}
	var rows []int
	for n > 0 {
		cols := min(n, 2)
		rows = append(rows, cols)
		n -= cols
	}
	return rows
}

// runTabShape maps a slot count to row widths inside the run tab's right-hand
// region. The run pane takes the left half, so the first column stacks up to
// three rows before a second column starts: a two-slot grid is one column of
// two rows, four slots are a square, and six fill two columns of three.
func runTabShape(n int) []int {
	if n <= 0 {
		return nil
	}
	cols := 1
	if n > 3 {
		cols = 2
	}
	rows := make([]int, 0, (n+cols-1)/cols)
	for left := n; left > 0; left -= cols {
		rows = append(rows, min(cols, left))
	}
	return rows
}

// wallShape is the row layout for a wall at either location.
func wallShape(runTab bool, n int) []int {
	if runTab {
		return runTabShape(n)
	}
	return shape(n)
}

// OpenWall reuses prev when a saved placeholder is still live, rebuilding any
// dead slots from the survivors. Otherwise it opens a new grid beside the run
// terminal's pane. A target other than the desktop app returns an empty Wall.
func OpenWall(ctx context.Context, opts WallOptions, prev *Wall) (Wall, error) {
	target := herdr.Detect(opts.Environ)
	if target.Kind != herdr.TargetCore {
		return Wall{}, nil
	}
	if opts.AppCommand == nil {
		if _, err := exec.LookPath("herdr-app"); err != nil {
			return Wall{}, fmt.Errorf("open run wall: %w", err)
		}
	}
	if opts.RunID == "" {
		return Wall{}, errors.New("wall needs a run id")
	}
	if opts.Worktree == "" {
		return Wall{}, errors.New("wall needs a worktree")
	}
	if opts.Terminal == "" {
		opts.Terminal = target.Terminal
	}
	client := &coreClient{command: execHC}
	if opts.CoreCommand != nil {
		client.command = opts.CoreCommand
	}
	app := &appClient{command: execHerdrApp}
	if opts.AppCommand != nil {
		app.command = opts.AppCommand
	}
	if prev != nil && len(prev.Slots) > 0 {
		if prev.RunTab {
			return resumeWall(ctx, client, app, *prev, opts)
		}
		if prev.Slots[0].Terminal != "" {
			info, live, err := readSlotTerminal(ctx, client, prev.Slots[0].Terminal, opts.RunID)
			if err != nil {
				return Wall{}, err
			}
			if live {
				return reuseWall(ctx, client, app, *prev, info, opts)
			}
		}
	}
	slotCount := opts.Slots
	if slotCount <= 0 {
		slotCount = defaultWallSlots
	}
	slotCount = min(slotCount, maxWallSlots)
	return startWall(ctx, client, app, opts, slotCount)
}

// reuseWall rebuilds the dead slots of an older separate-space wall. Its
// topology stays the two-column grid it was built with.
func reuseWall(
	ctx context.Context,
	client *coreClient,
	app *appClient,
	prev Wall,
	slot0Info terminalInfo,
	opts WallOptions,
) (Wall, error) {
	wall := Wall{
		Space: prev.Space,
		Tab:   prev.Tab,
		Slots: append([]Slot(nil), prev.Slots...),
	}
	if slot0Info.Labels["herdr.space"] != "" {
		wall.Space = slot0Info.Labels["herdr.space"]
	}
	if slot0Info.Labels["herdr.tab"] != "" {
		wall.Tab = slot0Info.Labels["herdr.tab"]
	}
	if _, err := liveSlots(ctx, client, &wall, opts, 1, 1); err != nil {
		return Wall{}, err
	}
	return repairSlots(ctx, client, app, wall, opts)
}

// resumeWall reuses a same-tab wall in the tab it was recorded in. It repairs
// every dead slot, slot 0 included, from a surviving placeholder, and starts a
// fresh grid only when none survives.
func resumeWall(
	ctx context.Context,
	client *coreClient,
	app *appClient,
	prev Wall,
	opts WallOptions,
) (Wall, error) {
	wall := Wall{
		Space:  prev.Space,
		Tab:    prev.Tab,
		RunTab: true,
		Slots:  append([]Slot(nil), prev.Slots...),
	}
	live, err := liveSlots(ctx, client, &wall, opts, 0, 0)
	if err != nil {
		return Wall{}, err
	}
	if live == 0 {
		slotCount := opts.Slots
		if slotCount <= 0 {
			slotCount = defaultWallSlots
		}
		return startWall(ctx, client, app, opts, min(slotCount, maxWallSlots))
	}
	return repairSlots(ctx, client, app, wall, opts)
}

// liveSlots re-reads each saved placeholder from start and clears the ones that
// are gone or belong to another run. It returns how many survive, plus the
// slots the caller already knows are live.
func liveSlots(
	ctx context.Context,
	client *coreClient,
	wall *Wall,
	opts WallOptions,
	start, known int,
) (int, error) {
	live := known
	for i := start; i < len(wall.Slots); i++ {
		if wall.Slots[i].Terminal == "" {
			wall.Slots[i] = Slot{}
			continue
		}
		_, ok, err := readSlotTerminal(ctx, client, wall.Slots[i].Terminal, opts.RunID)
		if err != nil {
			return 0, err
		}
		if !ok {
			wall.Slots[i] = Slot{}
			continue
		}
		live++
	}
	return live, nil
}

// repairSlots rebuilds every dead slot from a live neighbor, using the wall's
// location shape. Only the placeholders this attempt created are cleaned up on
// failure, in reverse order.
func repairSlots(
	ctx context.Context,
	client *coreClient,
	app *appClient,
	wall Wall,
	opts WallOptions,
) (Wall, error) {
	rows := wallShape(wall.RunTab, len(wall.Slots))
	var created []string
	for i := range wall.Slots {
		if wall.Slots[i].Terminal != "" {
			continue
		}
		neighborPane, dir := liveNeighbor(wall.Slots, i, rows)
		if neighborPane == "" {
			cleanupTerminals(ctx, client, created)
			return Wall{}, fmt.Errorf("rebuild wall slot %d: no live neighbor pane", i)
		}
		res, err := app.splitPane(ctx, neighborPane, dir, slotArgv(i))
		if err != nil {
			cleanupTerminals(ctx, client, created)
			return Wall{}, fmt.Errorf("rebuild wall slot %d: %w", i, err)
		}
		created = append(created, res.Terminal)
		if err := labelSlot(ctx, client, res.Terminal, opts); err != nil {
			cleanupTerminals(ctx, client, created)
			return Wall{}, fmt.Errorf("label rebuilt wall slot %d: %w", i, err)
		}
		wall.Slots[i] = Slot{
			Pane:     res.Pane,
			Terminal: res.Terminal,
		}
	}
	return wall, nil
}

// splitNeighbor picks the pane and direction that rebuild idx in the given row
// layout. Slots in a row split right from their left neighbor; the first slot
// of a later row splits down from the row above's first slot, so every row
// stays a band of the saved shape.
func splitNeighbor(slots []Slot, idx int, rows []int) (pane, dir string) {
	rowStart := 0
	above := -1
	for _, cols := range rows {
		if idx < rowStart+cols {
			if col := idx - rowStart; col > 0 && slots[idx-1].Pane != "" {
				return slots[idx-1].Pane, "right"
			}
			if above >= 0 && above < len(slots) && slots[above].Pane != "" {
				return slots[above].Pane, "down"
			}
			break
		}
		above = rowStart
		rowStart += cols
	}
	for j := idx - 1; j >= 0; j-- {
		if slots[j].Pane != "" {
			return slots[j].Pane, "down"
		}
	}
	return "", ""
}

// liveNeighbor is the pane and direction that rebuilds idx in this layout. When
// no slot above or left survives, the nearest later live slot splits right for
// it, so a closed slot 0 recovers beside its neighbor.
func liveNeighbor(slots []Slot, idx int, rows []int) (pane, dir string) {
	if pane, dir := splitNeighbor(slots, idx, rows); pane != "" {
		return pane, dir
	}
	for j, s := range slots {
		if j != idx && s.Pane != "" {
			return s.Pane, "right"
		}
	}
	return "", ""
}

// startWall splits the run terminal's pane right for slot 0 and lays the rest
// of the grid out beside it. Every placeholder it creates is labeled with the
// run's ownership; a failure cleans up only those placeholders.
func startWall(
	ctx context.Context,
	client *coreClient,
	app *appClient,
	opts WallOptions,
	slotCount int,
) (Wall, error) {
	location, err := locateRunPane(ctx, app, opts.Terminal)
	if err != nil {
		return Wall{}, err
	}
	wall := Wall{Space: location.Space, Tab: location.Tab, RunTab: true}

	res, err := app.splitPane(ctx, location.Pane, "right", slotArgv(0))
	if err != nil {
		return Wall{}, fmt.Errorf("open run wall: %w", err)
	}
	created := []string{res.Terminal}
	cleanupOnErr := func(err error) (Wall, error) {
		cleanupTerminals(ctx, client, created)
		return Wall{}, err
	}
	if err := labelSlot(ctx, client, res.Terminal, opts); err != nil {
		return cleanupOnErr(fmt.Errorf("label wall slot 0: %w", err))
	}

	rows := runTabShape(slotCount)
	slots := make([]Slot, slotCount)
	slots[0] = Slot{Pane: res.Pane, Terminal: res.Terminal}

	rowStarts := make([]int, len(rows))
	pos := 0
	for r, cols := range rows {
		rowStarts[r] = pos
		pos += cols
	}

	for r := 1; r < len(rows); r++ {
		idx := rowStarts[r]
		prevRowPane := slots[rowStarts[r-1]].Pane
		res, err := app.splitPane(ctx, prevRowPane, "down", slotArgv(idx))
		if err != nil {
			return cleanupOnErr(fmt.Errorf("split wall row %d: %w", r, err))
		}
		created = append(created, res.Terminal)
		if err := labelSlot(ctx, client, res.Terminal, opts); err != nil {
			return cleanupOnErr(fmt.Errorf("label wall slot %d: %w", idx, err))
		}
		slots[idx] = Slot{Pane: res.Pane, Terminal: res.Terminal}
	}

	for r, cols := range rows {
		for c := 1; c < cols; c++ {
			idx := rowStarts[r] + c
			prevColPane := slots[idx-1].Pane
			res, err := app.splitPane(ctx, prevColPane, "right", slotArgv(idx))
			if err != nil {
				return cleanupOnErr(fmt.Errorf("split wall slot %d: %w", idx, err))
			}
			created = append(created, res.Terminal)
			if err := labelSlot(ctx, client, res.Terminal, opts); err != nil {
				return cleanupOnErr(fmt.Errorf("label wall slot %d: %w", idx, err))
			}
			slots[idx] = Slot{Pane: res.Pane, Terminal: res.Terminal}
		}
	}

	wall.Slots = slots
	return wall, nil
}

// runLocation is where the run terminal sits in the app: the tab a new grid
// joins and the pane it splits from.
type runLocation struct {
	Space string
	Tab   string
	Pane  string
}

// locateRunPane finds the run terminal's space, tab, and pane. It runs before
// any app mutation, so a missing or pane-less run terminal leaves the window
// alone.
func locateRunPane(ctx context.Context, app *appClient, terminal string) (runLocation, error) {
	if terminal == "" {
		return runLocation{}, errors.New("open run wall: no run terminal")
	}
	state, err := app.ls(ctx)
	if err != nil {
		return runLocation{}, fmt.Errorf("open run wall: %w", err)
	}
	for _, sp := range state.Spaces {
		for _, tb := range sp.Tabs {
			for _, term := range tb.Terminals {
				if term.Terminal == terminal && term.Pane != "" {
					return runLocation{Space: sp.ID, Tab: tb.ID, Pane: term.Pane}, nil
				}
			}
		}
	}
	return runLocation{}, fmt.Errorf("open run wall: run terminal %s has no pane in herdr-app ls", terminal)
}

func slotArgv(index int) []string {
	return []string{
		"sh", "-c",
		fmt.Sprintf("printf 'slot %d\\n'; while :; do sleep 3600; done", index+1),
	}
}

func labelSlot(ctx context.Context, client *coreClient, terminal string, opts WallOptions) error {
	args := []string{
		"label", terminal, "--json",
		"gv.run=" + opts.RunID,
		"gv.role=slot",
	}
	if opts.Change != "" {
		args = append(args, "gv.change="+opts.Change)
	}
	if _, err := client.call(ctx, args...); err != nil {
		return err
	}
	return nil
}

func cleanupTerminals(ctx context.Context, client *coreClient, terminals []string) {
	for _, addr := range slices.Backward(terminals) {
		_, _ = client.call(ctx, "kill", addr, "--json")
		_, _ = client.call(ctx, "rm", addr, "--json")
	}
}

// readSlotTerminal reads a saved slot's placeholder terminal. live is false
// when the terminal is gone, finished, or does not belong to this run's grid.
// Both labels matter: the run terminal carries gv.run too and is never a slot.
func readSlotTerminal(
	ctx context.Context,
	client *coreClient,
	terminalAddr string,
	runID string,
) (terminalInfo, bool, error) {
	args := []string{"get", terminalAddr, "--json"}
	data, err := client.call(ctx, args...)
	if err != nil {
		if isNotFound(err) {
			return terminalInfo{}, false, nil
		}
		return terminalInfo{}, false, fmt.Errorf("read run wall terminal %s: %w", terminalAddr, err)
	}
	var terminal terminalInfo
	if err := decodeHC(args, data, &terminal); err != nil {
		return terminalInfo{}, false, err
	}
	if terminal.State != "live" ||
		terminal.Labels["gv.run"] != runID ||
		terminal.Labels["gv.role"] != "slot" {
		return terminalInfo{}, false, nil
	}
	return terminal, true, nil
}
