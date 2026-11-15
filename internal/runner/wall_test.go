package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wallFakeHC answers the hc commands the wall uses.
type wallFakeHC struct {
	mu    sync.Mutex
	calls [][]string
	// getsByAddr maps terminal address -> replies, or uses defaultGets when nil.
	getsByAddr map[string][]terminalInfo
	// gets holds the reply to each `hc get`. The last reply repeats, so a
	// read-back test does not need to script every poll.
	gets   []terminalInfo
	getErr error
	// misses makes that many `hc get` calls answer not_found first.
	misses int
	// labelErr fails the label call for one terminal address.
	labelErr map[string]error
}

func (f *wallFakeHC) command(_ context.Context, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))
	switch args[0] {
	case "get":
		addr := args[1]
		if f.misses > 0 {
			f.misses--
			return nil, notFoundHC(addr), errors.New("exit status 3")
		}
		if f.getErr != nil {
			return nil, nil, f.getErr
		}
		if f.getsByAddr != nil {
			seq := f.getsByAddr[addr]
			if len(seq) == 0 {
				return nil, notFoundHC(addr), errors.New("exit status 3")
			}
			reply := seq[0]
			if len(seq) > 1 {
				f.getsByAddr[addr] = seq[1:]
			}
			return jsonBytes(reply), nil, nil
		}
		if len(f.gets) == 0 {
			return nil, nil, errors.New("unexpected hc get")
		}
		reply := f.gets[0]
		if len(f.gets) > 1 {
			f.gets = f.gets[1:]
		}
		return jsonBytes(reply), nil, nil
	case "label":
		if err := f.labelErr[args[1]]; err != nil {
			return nil, jsonBytes(
					map[string]any{"error": map[string]any{"message": err.Error()}},
				), errors.New(
					"exit status 1",
				)
		}
		return []byte("{}"), nil, nil
	case "kill", "rm":
		return []byte("{}"), nil, nil
	default:
		return nil, nil, fmt.Errorf("unexpected hc call %q", args[0])
	}
}

func (f *wallFakeHC) callsMatching(prefix ...string) [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]string
	for _, call := range f.calls {
		if len(call) < len(prefix) {
			continue
		}
		match := true
		for i := range prefix {
			if call[i] != prefix[i] {
				match = false
				break
			}
		}
		if match {
			out = append(out, call)
		}
	}
	return out
}

// wallFakeApp answers the herdr-app commands the wall uses.
type wallFakeApp struct {
	mu          sync.Mutex
	calls       [][]string
	lsState     appLS
	lsErr       error
	splits      []paneSplitResult
	splitErr    error
	splitFailAt int // 1-based split call that fails; 0 never fails
	splitCalls  int
	showErr     error
	showPaneErr map[string]error
	nextIdx     int
	statusState appStatus
	statusErr   error
	commandErrs map[string]error
}

// runTabApp returns a fake app whose window shows the run terminal in the
// run's tab.
func runTabApp(terminal, pane string) *wallFakeApp {
	app := &wallFakeApp{}
	app.lsState = appLS{
		Spaces: []appSpace{{
			ID: "sp-run",
			Tabs: []appTab{{
				ID:        "tb-run",
				Terminals: []appTerminal{{Terminal: terminal, Pane: pane}},
			}},
		}},
	}
	return app
}

func (f *wallFakeApp) command(_ context.Context, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))
	if len(args) == 0 {
		return nil, nil, errors.New("empty herdr-app call")
	}
	switch args[0] {
	case "ls":
		if f.lsErr != nil {
			return nil, []byte(f.lsErr.Error()), errors.New("exit status 1")
		}
		return jsonBytes(f.lsState), nil, nil
	case "status":
		if f.statusErr != nil {
			return nil, []byte(f.statusErr.Error()), errors.New("exit status 1")
		}
		return jsonBytes(f.statusState), nil, nil
	case "do":
		if len(args) < 3 {
			return nil, nil, errors.New("herdr-app do needs command and payload")
		}
		if cmdErr := f.commandErrs[args[1]]; cmdErr != nil {
			return jsonBytes(appError{Error: cmdErr.Error()}), nil, errors.New("exit status 1")
		}
		switch args[1] {
		case "pane.split":
			f.splitCalls++
			if f.splitErr != nil {
				return jsonBytes(appError{Error: f.splitErr.Error()}), nil, errors.New("exit status 1")
			}
			if f.splitFailAt > 0 && f.splitCalls == f.splitFailAt {
				return jsonBytes(appError{Error: "split failed"}), nil, errors.New("exit status 1")
			}
			var res paneSplitResult
			if len(f.splits) > 0 {
				res = f.splits[0]
				f.splits = f.splits[1:]
			} else {
				f.nextIdx++
				res = paneSplitResult{
					Pane:     fmt.Sprintf("p%d", f.nextIdx+1),
					Terminal: fmt.Sprintf("t%d", f.nextIdx+10),
				}
			}
			return jsonBytes(res), nil, nil
		case "terminal.show":
			if f.showErr != nil {
				return jsonBytes(appError{Error: f.showErr.Error()}), nil, errors.New("exit status 1")
			}
			var req struct {
				Pane string `json:"pane"`
			}
			if len(f.showPaneErr) > 0 && json.Unmarshal([]byte(args[2]), &req) == nil {
				if paneErr := f.showPaneErr[req.Pane]; paneErr != nil {
					return jsonBytes(appError{Error: paneErr.Error()}), nil, errors.New("exit status 1")
				}
			}
			return jsonBytes(map[string]any{"ok": true}), nil, nil
		case "space.select", "tab.select", "pane.focus":
			return jsonBytes(map[string]any{"ok": true}), nil, nil
		default:
			return jsonBytes(appError{Error: "unknown command"}), nil, errors.New("exit status 1")
		}
	default:
		return nil, nil, fmt.Errorf("unexpected herdr-app call %q", args[0])
	}
}

type splitRequest struct {
	Pane      string   `json:"pane"`
	Direction string   `json:"direction"`
	Argv      []string `json:"argv"`
}

func (f *wallFakeApp) splitRequests() []splitRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []splitRequest
	for _, call := range f.calls {
		if len(call) >= 3 && call[0] == "do" && call[1] == "pane.split" {
			var req splitRequest
			if json.Unmarshal([]byte(call[2]), &req) == nil {
				out = append(out, req)
			}
		}
	}
	return out
}

func (f *wallFakeApp) showRequests() []struct {
	Terminal string `json:"terminal"`
	Pane     string `json:"pane"`
} {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []struct {
		Terminal string `json:"terminal"`
		Pane     string `json:"pane"`
	}
	for _, call := range f.calls {
		if len(call) >= 3 && call[0] == "do" && call[1] == "terminal.show" {
			var req struct {
				Terminal string `json:"terminal"`
				Pane     string `json:"pane"`
			}
			if json.Unmarshal([]byte(call[2]), &req) == nil {
				out = append(out, req)
			}
		}
	}
	return out
}

// statusCalls counts focus snapshots.
func (f *wallFakeApp) statusCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	calls := 0
	for _, call := range f.calls {
		if len(call) > 0 && call[0] == "status" {
			calls++
		}
	}
	return calls
}

// focusRequest is one focus-restore command.
type focusRequest struct {
	Command string
	ID      string
	Pane    string
}

// focusRequests returns the space, tab, and pane restores in call order.
func (f *wallFakeApp) focusRequests() []focusRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []focusRequest
	for _, call := range f.calls {
		if len(call) < 3 || call[0] != "do" {
			continue
		}
		switch call[1] {
		case "space.select", "tab.select":
			var req struct {
				ID string `json:"id"`
			}
			if json.Unmarshal([]byte(call[2]), &req) == nil {
				out = append(out, focusRequest{Command: call[1], ID: req.ID})
			}
		case "pane.focus":
			var req struct {
				Pane string `json:"pane"`
			}
			if json.Unmarshal([]byte(call[2]), &req) == nil {
				out = append(out, focusRequest{Command: call[1], Pane: req.Pane})
			}
		}
	}
	return out
}

func wallTestOptions(fakeHC *wallFakeHC, fakeApp *wallFakeApp) WallOptions {
	return WallOptions{
		Worktree:    "/tmp/run-worktree",
		RunID:       "20261111-120000-live-run-view",
		Change:      "live-run-view",
		Terminal:    "t16",
		Environ:     []string{"HC_TERMINAL_ID=t16"},
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}
}

// slotLabels are the ownership labels every placeholder carries.
func slotLabels(runID string) map[string]string {
	return map[string]string{
		"gv.run":  runID,
		"gv.role": "slot",
	}
}

func TestShape(t *testing.T) {
	t.Parallel()
	cases := []struct {
		n    int
		want []int
	}{
		{0, nil},
		{1, []int{1}},
		{2, []int{2}},
		{3, []int{2, 1}},
		{4, []int{2, 2}},
		{5, []int{2, 2, 1}},
		{6, []int{2, 2, 2}},
		{7, []int{2, 2, 2, 1}},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, shape(tc.n), "shape(%d)", tc.n)
	}
}

func TestRunTabShape(t *testing.T) {
	t.Parallel()
	cases := []struct {
		n    int
		want []int
	}{
		{0, nil},
		{1, []int{1}},
		{2, []int{1, 1}},
		{3, []int{1, 1, 1}},
		{4, []int{2, 2}},
		{5, []int{2, 2, 1}},
		{6, []int{2, 2, 2}},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, runTabShape(tc.n), "runTabShape(%d)", tc.n)
	}
	assert.Equal(t, shape(6), wallShape(false, 6))
	assert.Equal(t, runTabShape(6), wallShape(true, 6))
}

func TestOpenWallBuildsGridBesideRunPane(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{
		Space:  "sp-run",
		Tab:    "tb-run",
		RunTab: true,
		Slots: []Slot{
			{Pane: "p2", Terminal: "t11"},
			{Pane: "p4", Terminal: "t13"},
			{Pane: "p3", Terminal: "t12"},
			{Pane: "p5", Terminal: "t14"},
		},
	}, wall)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 4)
	// Slot 0 splits right from the run pane; slot 1 splits down from it, so a
	// two-slot grid is one column of two rows.
	assert.Equal(t, splitRequest{Pane: "p0", Direction: "right", Argv: slotArgv(0)}, splits[0])
	assert.Equal(t, splitRequest{Pane: "p2", Direction: "down", Argv: slotArgv(2)}, splits[1])
	assert.Equal(t, splitRequest{Pane: "p2", Direction: "right", Argv: slotArgv(1)}, splits[2])
	assert.Equal(t, splitRequest{Pane: "p3", Direction: "right", Argv: slotArgv(3)}, splits[3])

	// The run terminal gains no space or tab labels, and no terminal is killed.
	assert.Empty(t, fakeHC.callsMatching("run"))
	labelCalls := fakeHC.callsMatching("label")
	require.Len(t, labelCalls, 4)
	assert.Equal(
		t,
		[]string{"label", "t11", "--json", "gv.run=" + opts.RunID, "gv.role=slot", "gv.change=live-run-view"},
		labelCalls[0],
	)
	assert.Empty(t, fakeHC.callsMatching("kill"))
}

func TestOpenWallOneSlotIsJustTheRunPanesNeighbor(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 1

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, []Slot{{Pane: "p2", Terminal: "t11"}}, wall.Slots)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p0", splits[0].Pane)
	assert.Equal(t, "right", splits[0].Direction)
}

func TestOpenWallTwoSlotsStackOnTheRight(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 2

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, []Slot{
		{Pane: "p2", Terminal: "t11"},
		{Pane: "p3", Terminal: "t12"},
	}, wall.Slots)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 2)
	assert.Equal(t, "p0", splits[0].Pane)
	assert.Equal(t, "right", splits[0].Direction)
	assert.Equal(t, "p2", splits[1].Pane)
	assert.Equal(t, "down", splits[1].Direction)
}

func TestOpenWallCapsAtSixInRunTab(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 8

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	require.Len(t, wall.Slots, 6)

	// Six slots -> runTabShape [2, 2, 2]: two row splits (down) then three col
	// splits (right), all inside the right-hand region.
	splits := fakeApp.splitRequests()
	require.Len(t, splits, 6)
	assert.Equal(t, "right", splits[0].Direction)
	assert.Equal(t, "down", splits[1].Direction)
	assert.Equal(t, "down", splits[2].Direction)
	assert.Equal(t, "right", splits[3].Direction)
	assert.Equal(t, "right", splits[4].Direction)
	assert.Equal(t, "right", splits[5].Direction)
}

func TestOpenWallFailsBeforeMutationWithoutRunPane(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		app   *wallFakeApp
		want  string
		empty bool
	}{
		{name: "run terminal missing", app: runTabApp("t99", "p0"), want: "no pane"},
		{name: "pane-less run terminal", app: runTabApp("t16", "")},
		{name: "lookup fails", app: &wallFakeApp{lsErr: errors.New("app down")}, want: "app down"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fakeHC := &wallFakeHC{}
			opts := wallTestOptions(fakeHC, tc.app)

			_, err := OpenWall(context.Background(), opts, nil)
			require.Error(t, err)
			assert.Contains(t, err.Error(), "open run wall")
			if tc.want != "" {
				assert.Contains(t, err.Error(), tc.want)
			}
			assert.Empty(t, fakeHC.calls, "a failed lookup mutates nothing")
			assert.Empty(t, tc.app.splitRequests())
		})
	}
}

func TestOpenWallCleansUpOnlyCreatedPlaceholders(t *testing.T) {
	t.Parallel()
	type failure struct {
		name       string
		splitFail  int
		labelErr   map[string]error
		wantKills  []string
		errMessage string
	}
	var cases []failure
	// The four splits of a four-slot grid, each failing in turn.
	for split := 1; split <= 4; split++ {
		kills := make([]string, 0, split-1)
		for created := split - 1; created >= 1; created-- {
			kills = append(kills, fmt.Sprintf("t%d", created+10))
		}
		message := "split wall"
		if split == 1 {
			message = "open run wall"
		}
		cases = append(cases, failure{
			name:       fmt.Sprintf("split %d", split),
			splitFail:  split,
			wantKills:  kills,
			errMessage: message,
		})
	}
	// Every placeholder label, in creation order: slot 0, row split, then the
	// two column splits.
	creation := []string{"t11", "t12", "t13", "t14"}
	for i, terminal := range creation {
		kills := make([]string, 0, i+1)
		for j := i; j >= 0; j-- {
			kills = append(kills, creation[j])
		}
		cases = append(cases, failure{
			name:       "label " + terminal,
			labelErr:   map[string]error{terminal: errors.New("label down")},
			wantKills:  kills,
			errMessage: "label wall slot",
		})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fakeHC := &wallFakeHC{labelErr: tc.labelErr}
			fakeApp := runTabApp("t16", "p0")
			fakeApp.splitFailAt = tc.splitFail
			opts := wallTestOptions(fakeHC, fakeApp)

			_, err := OpenWall(context.Background(), opts, nil)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.errMessage)

			killed := []string{}
			for _, call := range fakeHC.callsMatching("kill") {
				killed = append(killed, call[1])
			}
			assert.Equal(t, tc.wantKills, killed)
			// The run terminal and any unrelated terminal are never killed.
			assert.NotContains(t, killed, "t16")
		})
	}
}

func TestOpenWallReusesLiveSlots(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space:  "sp-real",
		Tab:    "tb-real",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t11"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {
			{
				Address: "t10",
				State:   "live",
				Labels: map[string]string{
					"herdr.space": "sp-real",
					"herdr.tab":   "tb-real",
					"gv.run":      opts.RunID,
					"gv.role":     "slot",
				},
			},
		},
		"t11": {{Address: "t11", State: "live", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, *prev, wall)
	assert.Empty(t, fakeHC.callsMatching("kill"), "a live wall is reused, not reopened")
	assert.Empty(t, fakeApp.calls, "live slots need no herdr-app calls")
}

func TestOpenWallRepairsDeadSlotDownTheRunTab(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{splits: []paneSplitResult{{Pane: "p9", Terminal: "t99"}}}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space:  "sp-real",
		Tab:    "tb-real",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t11"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "live", Labels: slotLabels(opts.RunID)}},
		"t11": {{Address: "t11", State: "finished", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, Wall{
		Space:  "sp-real",
		Tab:    "tb-real",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Pane: "p9", Terminal: "t99"},
		},
	}, wall)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "down", splits[0].Direction, "a two-slot run-tab grid repairs downward")
	assert.Len(t, fakeHC.callsMatching("label", "t99"), 1)
}

func TestOpenWallRepairsDeadSlotZeroFromNeighbor(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{splits: []paneSplitResult{{Pane: "p9", Terminal: "t99"}}}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space:  "sp-real",
		Tab:    "tb-real",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t11"},
			{Role: "reviewer-2", Pane: "p3", Terminal: "t12"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "finished", Labels: slotLabels(opts.RunID)}},
		"t11": {{Address: "t11", State: "live", Labels: slotLabels(opts.RunID)}},
		"t12": {{Address: "t12", State: "live", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, "sp-real", wall.Space, "a surviving slot keeps the recorded tab")
	assert.Equal(t, "tb-real", wall.Tab)
	assert.True(t, wall.RunTab)
	assert.Equal(t, "p9", wall.Slots[0].Pane)
	assert.Equal(t, "p2", wall.Slots[1].Pane)
	assert.Equal(t, "p3", wall.Slots[2].Pane)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1, "only slot 0 is rebuilt")
	assert.Equal(t, "p2", splits[0].Pane)
}

func TestOpenWallNeverTreatsTheRunTerminalAsASlot(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 2
	prev := &Wall{
		Space:  "sp-run",
		Tab:    "tb-run",
		RunTab: true,
		Slots: []Slot{
			// The run terminal carries gv.run but not gv.role=slot.
			{Pane: "p0", Terminal: "t16"},
			// An agent carries its own role, not the slot label.
			{Pane: "p5", Terminal: "t50"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t16": {{Address: "t16", State: "live", Labels: map[string]string{"gv.run": opts.RunID, "gv.role": "worker"}}},
		"t50": {
			{Address: "t50", State: "live", Labels: map[string]string{"gv.run": opts.RunID, "gv.role": "reviewer-1"}},
		},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, []Slot{
		{Pane: "p2", Terminal: "t11"},
		{Pane: "p3", Terminal: "t12"},
	}, wall.Slots, "both impostors are replaced by a fresh grid")
	assert.Empty(t, fakeHC.callsMatching("kill"), "the run terminal and agent are never cleaned up")
}

func TestOpenWallStartsFreshWhenEveryRunTabSlotIsGone(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space:  "sp-old",
		Tab:    "tb-old",
		RunTab: true,
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t11"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "finished", Labels: slotLabels(opts.RunID)}},
		"t11": {{Address: "t11", State: "finished", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, "sp-run", wall.Space)
	assert.Equal(t, "tb-run", wall.Tab)
	assert.Equal(t, []Slot{
		{Pane: "p2", Terminal: "t11"},
		{Pane: "p4", Terminal: "t13"},
		{Pane: "p3", Terminal: "t12"},
		{Pane: "p5", Terminal: "t14"},
	}, wall.Slots)
	assert.Equal(t, "p0", fakeApp.splitRequests()[0].Pane, "the fresh grid splits the run pane")
}

func TestOpenWallReusesLegacyWallUnchanged(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{splits: []paneSplitResult{{Pane: "p9", Terminal: "t99"}}}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space: "sp-legacy",
		Tab:   "tb-legacy",
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Role: "reviewer-1", Pane: "p2", Terminal: "t11"},
			{Role: "reviewer-2", Pane: "p3", Terminal: "t12"},
		},
	}
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {
			{
				Address: "t10",
				State:   "live",
				Labels: map[string]string{
					"herdr.space": "sp-legacy",
					"herdr.tab":   "tb-legacy",
					"gv.run":      opts.RunID,
					"gv.role":     "slot",
				},
			},
		},
		"t11": {{Address: "t11", State: "live", Labels: slotLabels(opts.RunID)}},
		"t12": {{Address: "t12", State: "finished", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.False(t, wall.RunTab, "a saved record without run_tab stays a separate-space wall")
	assert.Equal(t, "sp-legacy", wall.Space)
	assert.Equal(t, "tb-legacy", wall.Tab)
	assert.Equal(t, "p1", wall.Slots[0].Pane)

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "down", splits[0].Direction, "a legacy wall keeps its two-column rows")
	for _, call := range fakeApp.calls {
		assert.NotEqual(t, "ls", call[0], "a legacy wall needs no run-pane lookup")
	}
}

func TestOpenWallStartsOverLegacyWallWhoseFirstSlotIsDead(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 1
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "finished", Labels: slotLabels(opts.RunID)}},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{
		Space: "sp-old",
		Tab:   "tb-old",
		Slots: []Slot{{Pane: "p0", Terminal: "t10"}},
	})
	require.NoError(t, err)
	assert.True(t, wall.RunTab)
	assert.Equal(t, "sp-run", wall.Space)
	assert.Len(t, wall.Slots, 1)
	assert.Empty(t, fakeHC.callsMatching("run"))
	assert.Empty(t, fakeHC.callsMatching("kill"))
}

func TestWallRecordWithoutRunTabDecodesAsLegacy(t *testing.T) {
	t.Parallel()
	var wall Wall
	require.NoError(t, json.Unmarshal(
		[]byte(`{"space":"sp-old","tab":"tb-old","slots":[{"pane":"p1","terminal":"t10"}]}`),
		&wall,
	))
	assert.False(t, wall.RunTab)
	assert.Equal(t, "sp-old", wall.Space)
	assert.Equal(t, "tb-old", wall.Tab)
	assert.Equal(t, []Slot{{Pane: "p1", Terminal: "t10"}}, wall.Slots)

	encoded, err := json.Marshal(Wall{Space: "sp", Tab: "tb", Slots: []Slot{{Pane: "p1", Terminal: "t10"}}})
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "run_tab")

	encoded, err = json.Marshal(Wall{Space: "sp", Tab: "tb", RunTab: true})
	require.NoError(t, err)
	assert.Contains(t, string(encoded), `"run_tab":true`)
}

func TestOpenWallOutsideDesktopAppIsNoWall(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Environ = nil

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{}, wall)
	assert.Empty(t, fakeHC.calls)
	assert.Empty(t, fakeApp.calls)
}

func TestOpenWallDerivesTerminalFromEnviron(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := runTabApp("t16", "p0")
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Terminal = ""
	opts.Slots = 1

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.True(t, wall.RunTab)
	assert.Equal(t, "p0", fakeApp.splitRequests()[0].Pane)
}

func TestAppClientShowTerminal(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	app := &appClient{command: fakeApp.command}

	require.NoError(t, app.showTerminal(context.Background(), "t5", "p1"))
	require.Len(t, fakeApp.calls, 1)
	assert.Equal(t, []string{"do", "terminal.show", `{"terminal":"t5","pane":"p1"}`}, fakeApp.calls[0])

	fakeApp.showErr = errors.New("no pane")
	err := app.showTerminal(context.Background(), "t5", "p1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no pane")
}

func TestOpenWallMissingHerdrApp(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	fakeHC := &wallFakeHC{}
	opts := WallOptions{
		Worktree:    "/tmp/work",
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Environ:     []string{"HERDR=1", "HC_TERMINAL_ID=t0"},
		CoreCommand: fakeHC.command,
	}

	_, err := OpenWall(context.Background(), opts, nil)
	require.ErrorIs(t, err, exec.ErrNotFound)
	assert.Empty(t, fakeHC.calls)
}

func TestSplitNeighborUsesLayoutShape(t *testing.T) {
	t.Parallel()
	slots := []Slot{
		{Pane: "p1"},
		{Pane: "p2"},
		{Pane: "p3"},
	}
	// A two-column legacy row repairs slot 1 from its left neighbor.
	pane, dir := splitNeighbor(slots[:2], 1, shape(2))
	assert.Equal(t, "p1", pane)
	assert.Equal(t, "right", dir)

	// The same two slots in the run tab stack.
	pane, dir = splitNeighbor(slots[:2], 1, runTabShape(2))
	assert.Equal(t, "p1", pane)
	assert.Equal(t, "down", dir)

	// A new row in a two-column run-tab grid starts under the first column.
	pane, dir = splitNeighbor(
		[]Slot{{Pane: "p1"}, {Pane: "p2"}, {Pane: "p3"}, {Pane: "p4"}, {}},
		4,
		runTabShape(5),
	)
	assert.Equal(t, "p3", pane)
	assert.Equal(t, "down", dir)

	// A missing slot 0 recovers from a later live slot.
	pane, dir = liveNeighbor([]Slot{{}, {Pane: "p2"}, {Pane: "p3"}}, 0, runTabShape(3))
	assert.Equal(t, "p2", pane)
	assert.Equal(t, "right", dir)
	assert.Empty(t, mustPane(liveNeighbor([]Slot{{}, {}}, 0, runTabShape(2))))
}

func mustPane(pane, _ string) string {
	return pane
}

func TestSlotArgvNamesTheSlot(t *testing.T) {
	t.Parallel()
	argv := slotArgv(2)
	require.Len(t, argv, 3)
	assert.True(t, slices.Contains(argv, "printf 'slot 3\\n'; while :; do sleep 3600; done"))
}
