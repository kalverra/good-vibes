package runner

// The run wall relies on Herdr behavior checked by hand on 2026-11-13 against
// hc 0.1.21 and herdr-app 0.1.15:
//
//   - `hc run --bg` with herdr.space and herdr.tab labels opens an unnamed
//     space and tab at the cwd without stealing focus.
//   - `herdr-app do pane.split` with explicit pane, direction, and argv splits
//     the target pane without stealing focus and returns JSON `{"pane", "terminal"}`.
//   - `hc run --bg` without herdr.* labels starts a plain sub-agent.
//   - `herdr-app do terminal.show` returns `{"ok": true}` and shows the
//     sub-agent in the slot's pane, but steals focus to the target space, tab,
//     and pane (`herdr-app ls` still reports the placeholder terminal).
//   - Showing a second live sub-agent into the same slot swaps cleanly;
//     killing both (`hc kill` + `hc rm`) leaves the placeholder terminal live
//     and reverts the pane back to it.
//   - Three same-direction splits (`right` twice) come out halved (1/2, 1/4,
//     1/4: 204, 100, 100 cols), not equal, so shape(n) caps rows at 2 columns.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/herdr"
)

const (
	// wallReadBackTimeout bounds the wait for Herdr to report the labels it
	// adopted for slot 0 and its pane in herdr-app ls.
	wallReadBackTimeout = 5 * time.Second
	// wallPoll is how often the read-back polls hc or herdr-app.
	wallPoll = 100 * time.Millisecond
	// defaultWallSlots is used when WallOptions.Slots is unset.
	defaultWallSlots = 4
	// maxWallSlots caps the grid size.
	maxWallSlots = 6
)

// Wall is the Herdr space, tab, and slot grid a run shows its agents in.
type Wall struct {
	Space string `json:"space"`
	Tab   string `json:"tab"`
	Slots []Slot `json:"slots,omitempty"`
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
	// Worktree is the run worktree. Slot 0 starts in it, so an unnamed space
	// is named after the worktree's folder.
	Worktree string
	// RunID identifies the run in terminal labels.
	RunID string
	// Change is the change slug. It names slot 0 and labels every placeholder.
	Change string
	// Slots is the number of grid slots to create. Zero defaults to 4; values
	// above 6 are capped at 6.
	Slots int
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

// OpenWall reuses prev when its first slot placeholder is live and carries
// gv.run=opts.RunID, rebuilding any dead non-zero slots. Otherwise it opens a
// new grid of labeled placeholder slots. A target other than the desktop app
// returns an empty Wall.
func OpenWall(ctx context.Context, opts WallOptions, prev *Wall) (Wall, error) {
	if herdr.Detect(opts.Environ).Kind != herdr.TargetCore {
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
	client := &coreClient{command: execHC}
	if opts.CoreCommand != nil {
		client.command = opts.CoreCommand
	}
	app := &appClient{command: execHerdrApp}
	if opts.AppCommand != nil {
		app.command = opts.AppCommand
	}
	if prev != nil && len(prev.Slots) > 0 && prev.Slots[0].Terminal != "" {
		info, live, err := readSlotTerminal(ctx, client, prev.Slots[0].Terminal, opts.RunID)
		if err != nil {
			return Wall{}, err
		}
		if live {
			return reuseWall(ctx, client, app, *prev, info, opts)
		}
	}
	slotCount := opts.Slots
	if slotCount <= 0 {
		slotCount = defaultWallSlots
	}
	slotCount = min(slotCount, maxWallSlots)
	return startWall(ctx, client, app, opts, slotCount)
}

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
	for i := 1; i < len(wall.Slots); i++ {
		live := false
		if wall.Slots[i].Terminal != "" {
			var err error
			_, live, err = readSlotTerminal(ctx, client, wall.Slots[i].Terminal, opts.RunID)
			if err != nil {
				return Wall{}, err
			}
		}
		if live {
			continue
		}
		neighborPane, dir := splitNeighbor(wall.Slots, i)
		if neighborPane == "" {
			return Wall{}, fmt.Errorf("rebuild wall slot %d: no live neighbor pane", i)
		}
		res, err := app.splitPane(ctx, neighborPane, dir, slotArgv(i))
		if err != nil {
			return Wall{}, fmt.Errorf("rebuild wall slot %d: %w", i, err)
		}
		if err := labelSlot(ctx, client, res.Terminal, opts); err != nil {
			cleanupTerminals(ctx, client, []string{res.Terminal})
			return Wall{}, fmt.Errorf("label rebuilt wall slot %d: %w", i, err)
		}
		wall.Slots[i] = Slot{
			Pane:     res.Pane,
			Terminal: res.Terminal,
		}
	}
	return wall, nil
}

func splitNeighbor(slots []Slot, idx int) (pane, dir string) {
	rows := shape(len(slots))
	rowStart := 0
	for _, cols := range rows {
		if idx < rowStart+cols {
			col := idx - rowStart
			if col > 0 && slots[idx-1].Pane != "" {
				return slots[idx-1].Pane, "right"
			}
			break
		}
		rowStart += cols
	}
	for j := idx - 1; j >= 0; j-- {
		if slots[j].Pane != "" {
			return slots[j].Pane, "down"
		}
	}
	return "", ""
}

// startWall starts slot 0 with herdr labels, reads back the adopted ids and
// pane id, splits the remaining slots, and labels every placeholder.
func startWall(
	ctx context.Context,
	client *coreClient,
	app *appClient,
	opts WallOptions,
	slotCount int,
) (Wall, error) {
	space, tab := wallIDs(opts.RunID)
	args := []string{
		"run", "--bg", "--json", "--no-notify",
		"--name", agentName(opts.Change, "slot", 0),
		"--cwd", opts.Worktree,
		"--label", "herdr.space=" + space,
		"--label", "herdr.tab=" + tab,
		"--label", "gv.run=" + opts.RunID,
		"--label", "gv.role=slot",
	}
	if opts.Change != "" {
		args = append(args, "--label", "gv.change="+opts.Change)
	}
	args = append(args, "--")
	args = append(args, slotArgv(0)...)
	data, err := client.call(ctx, args...)
	if err != nil {
		return Wall{}, fmt.Errorf("open run wall: %w", err)
	}
	var terminal terminalInfo
	if err := decodeHC([]string{"run"}, data, &terminal); err != nil {
		return Wall{}, err
	}
	if terminal.Address == "" {
		return Wall{}, errors.New("open run wall: hc run returned no terminal address")
	}

	created := []string{terminal.Address}
	cleanupOnErr := func(err error) (Wall, error) {
		cleanupTerminals(ctx, client, created)
		return Wall{}, err
	}

	wall, err := readWallBack(ctx, client, Wall{Space: space, Tab: tab}, terminal.Address)
	if err != nil {
		return cleanupOnErr(err)
	}
	slot0Pane, err := waitSlotPane(ctx, app, terminal.Address)
	if err != nil {
		return cleanupOnErr(err)
	}

	rows := shape(slotCount)
	slots := make([]Slot, slotCount)
	slots[0] = Slot{Pane: slot0Pane, Terminal: terminal.Address}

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

// wallIDs proposes the space and tab ids for one run. The same run id always
// maps to the same ids, so a resume can find what Herdr adopted.
func wallIDs(runID string) (space, tab string) {
	sum := sha256.Sum256([]byte(runID))
	id := "gv-" + hex.EncodeToString(sum[:6])
	return id, id + "-w"
}

// readSlotTerminal reads a saved slot's placeholder terminal. live is false when
// the terminal is gone, finished, or belongs to another run.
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
	if terminal.State != "live" || terminal.Labels["gv.run"] != runID {
		return terminalInfo{}, false, nil
	}
	return terminal, true, nil
}

// readWallBack waits for slot 0 to report both herdr labels, so the record
// keeps the ids Herdr actually adopted.
func readWallBack(ctx context.Context, client *coreClient, wall Wall, terminalAddr string) (Wall, error) {
	ctx, cancel := context.WithTimeout(ctx, wallReadBackTimeout)
	defer cancel()
	args := []string{"get", terminalAddr, "--json"}
	for {
		data, err := client.call(ctx, args...)
		if err != nil {
			return Wall{}, fmt.Errorf("read run wall terminal %s: %w", terminalAddr, err)
		}
		var terminal terminalInfo
		if err := decodeHC(args, data, &terminal); err != nil {
			return Wall{}, err
		}
		if terminal.Labels["herdr.space"] != "" && terminal.Labels["herdr.tab"] != "" {
			wall.Space = terminal.Labels["herdr.space"]
			wall.Tab = terminal.Labels["herdr.tab"]
			return wall, nil
		}
		select {
		case <-ctx.Done():
			return Wall{}, fmt.Errorf(
				"run wall terminal %s has no herdr labels: %w",
				terminalAddr,
				ctx.Err(),
			)
		case <-time.After(wallPoll):
		}
	}
}

func waitSlotPane(ctx context.Context, app *appClient, terminalAddr string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, wallReadBackTimeout)
	defer cancel()
	for {
		state, err := app.ls(ctx)
		if err != nil {
			return "", err
		}
		for _, sp := range state.Spaces {
			for _, tb := range sp.Tabs {
				for _, term := range tb.Terminals {
					if term.Terminal == terminalAddr && term.Pane != "" {
						return term.Pane, nil
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf(
				"run wall terminal %s has no pane in herdr-app ls: %w",
				terminalAddr,
				ctx.Err(),
			)
		case <-time.After(wallPoll):
		}
	}
}
