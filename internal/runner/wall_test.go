package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wallFakeHC answers the hc commands OpenWall uses.
type wallFakeHC struct {
	mu     sync.Mutex
	calls  [][]string
	run    terminalInfo
	runErr error
	// gets maps terminal address -> replies, or uses defaultGets when nil.
	getsByAddr map[string][]terminalInfo
	// gets holds the reply to each `hc get`. The last reply repeats, so a
	// read-back test does not need to script every poll.
	gets   []terminalInfo
	getErr error
	// misses makes that many `hc get` calls answer not_found first.
	misses int
}

func (f *wallFakeHC) command(_ context.Context, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))
	switch args[0] {
	case "run":
		if f.runErr != nil {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{"kind": "spawn_failed", "message": f.runErr.Error()},
			}), errors.New("exit status 1")
		}
		return jsonBytes(f.run), nil, nil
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
	case "label", "kill", "rm":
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

// wallFakeApp answers the herdr-app commands OpenWall uses.
type wallFakeApp struct {
	mu          sync.Mutex
	calls       [][]string
	lsState     appLS
	lsErr       error
	splits      []paneSplitResult
	splitErr    error
	showErr     error
	showPaneErr map[string]error
	nextIdx     int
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
	case "do":
		if len(args) < 3 {
			return nil, nil, errors.New("herdr-app do needs command and payload")
		}
		switch args[1] {
		case "pane.split":
			if f.splitErr != nil {
				return jsonBytes(appError{Error: f.splitErr.Error()}), nil, errors.New("exit status 1")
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
		default:
			return jsonBytes(appError{Error: "unknown command"}), nil, errors.New("exit status 1")
		}
	default:
		return nil, nil, fmt.Errorf("unexpected herdr-app call %q", args[0])
	}
}

func (f *wallFakeApp) splitRequests() []struct {
	Pane      string   `json:"pane"`
	Direction string   `json:"direction"`
	Argv      []string `json:"argv"`
} {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []struct {
		Pane      string   `json:"pane"`
		Direction string   `json:"direction"`
		Argv      []string `json:"argv"`
	}
	for _, call := range f.calls {
		if len(call) >= 3 && call[0] == "do" && call[1] == "pane.split" {
			var req struct {
				Pane      string   `json:"pane"`
				Direction string   `json:"direction"`
				Argv      []string `json:"argv"`
			}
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

func wallTestOptions(fakeHC *wallFakeHC, fakeApp *wallFakeApp) WallOptions {
	return WallOptions{
		Worktree:    "/tmp/run-worktree",
		RunID:       "20261111-120000-live-run-view",
		Change:      "live-run-view",
		Environ:     []string{"HC_TERMINAL_ID=t16"},
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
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

func TestOpenWallBuildsGridAndLabelsPlaceholders(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t10", State: "live"}}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	space, tab := wallIDs(opts.RunID)
	fakeHC.gets = []terminalInfo{{
		Address: "t10",
		State:   "live",
		Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
	}}
	fakeApp.lsState = appLS{
		Spaces: []appSpace{{
			ID: space,
			Tabs: []appTab{{
				ID:        tab,
				Terminals: []appTerminal{{Terminal: "t10", Pane: "p1"}},
			}},
		}},
	}

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{
		Space: space,
		Tab:   tab,
		Slots: []Slot{
			{Pane: "p1", Terminal: "t10"},
			{Pane: "p3", Terminal: "t12"},
			{Pane: "p2", Terminal: "t11"},
			{Pane: "p4", Terminal: "t13"},
		},
	}, wall)

	runCalls := fakeHC.callsMatching("run")
	require.Len(t, runCalls, 1)
	assert.Equal(t, []string{
		"run", "--bg", "--json", "--no-notify",
		"--name", "live-run-view-slot",
		"--cwd", "/tmp/run-worktree",
		"--label", "herdr.space=" + space,
		"--label", "herdr.tab=" + tab,
		"--label", "gv.run=" + opts.RunID,
		"--label", "gv.role=slot",
		"--label", "gv.change=live-run-view",
		"--", "sh", "-c", "printf 'slot 1\\n'; while :; do sleep 3600; done",
	}, runCalls[0])

	splits := fakeApp.splitRequests()
	require.Len(t, splits, 3)
	// Row 1 created first (down from p1 -> p2), then col splits (right from p1 -> p3, right from p2 -> p4).
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "down", splits[0].Direction)
	assert.Equal(t, "p1", splits[1].Pane)
	assert.Equal(t, "right", splits[1].Direction)
	assert.Equal(t, "p2", splits[2].Pane)
	assert.Equal(t, "right", splits[2].Direction)

	labelCalls := fakeHC.callsMatching("label")
	require.Len(t, labelCalls, 3)
	assert.Equal(
		t,
		[]string{"label", "t11", "--json", "gv.run=" + opts.RunID, "gv.role=slot", "gv.change=live-run-view"},
		labelCalls[0],
	)
	assert.Equal(
		t,
		[]string{"label", "t12", "--json", "gv.run=" + opts.RunID, "gv.role=slot", "gv.change=live-run-view"},
		labelCalls[1],
	)
	assert.Equal(
		t,
		[]string{"label", "t13", "--json", "gv.run=" + opts.RunID, "gv.role=slot", "gv.change=live-run-view"},
		labelCalls[2],
	)
}

func TestOpenWallRespectsSlotsAndCapsAtSix(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t10", State: "live"}}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 8
	fakeHC.gets = []terminalInfo{{
		Address: "t10",
		State:   "live",
		Labels:  map[string]string{"herdr.space": "sp-real", "herdr.tab": "tb-real", "gv.run": opts.RunID},
	}}
	fakeApp.lsState = appLS{
		Spaces: []appSpace{{
			ID: "sp-real",
			Tabs: []appTab{{
				ID:        "tb-real",
				Terminals: []appTerminal{{Terminal: "t10", Pane: "p1"}},
			}},
		}},
	}

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, "sp-real", wall.Space)
	assert.Equal(t, "tb-real", wall.Tab)
	require.Len(t, wall.Slots, 6)

	// 6 slots -> shape [2, 2, 2]: 2 row splits (down) then 3 col splits (right).
	splits := fakeApp.splitRequests()
	require.Len(t, splits, 5)
	assert.Equal(t, "down", splits[0].Direction)
	assert.Equal(t, "down", splits[1].Direction)
	assert.Equal(t, "right", splits[2].Direction)
	assert.Equal(t, "right", splits[3].Direction)
	assert.Equal(t, "right", splits[4].Direction)
}

func TestOpenWallReusesLiveSlots(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space: "sp-real",
		Tab:   "tb-real",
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
				Labels:  map[string]string{"herdr.space": "sp-real", "herdr.tab": "tb-real", "gv.run": opts.RunID},
			},
		},
		"t11": {{Address: "t11", State: "live", Labels: map[string]string{"gv.run": opts.RunID}}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, *prev, wall)
	assert.Empty(t, fakeHC.callsMatching("run"), "a live wall is reused, not reopened")
	assert.Empty(t, fakeApp.calls, "live slots need no herdr-app calls")
}

func TestOpenWallRebuildsDeadSlotOnResume(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{}
	fakeApp := &wallFakeApp{
		splits: []paneSplitResult{{Pane: "p9", Terminal: "t99"}},
	}
	opts := wallTestOptions(fakeHC, fakeApp)
	prev := &Wall{
		Space: "sp-real",
		Tab:   "tb-real",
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
				Labels:  map[string]string{"herdr.space": "sp-real", "herdr.tab": "tb-real", "gv.run": opts.RunID},
			},
		},
		"t11": {{Address: "t11", State: "finished", Labels: map[string]string{"gv.run": opts.RunID}}},
	}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, Wall{
		Space: "sp-real",
		Tab:   "tb-real",
		Slots: []Slot{
			{Role: "worker", Pane: "p1", Terminal: "t10"},
			{Pane: "p9", Terminal: "t99"},
		},
	}, wall)
	splits := fakeApp.splitRequests()
	require.Len(t, splits, 1)
	assert.Equal(t, "p1", splits[0].Pane)
	assert.Equal(t, "right", splits[0].Direction)
	assert.Len(t, fakeHC.callsMatching("label", "t99"), 1)
}

func TestOpenWallStartsOverDeadFirstSlot(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t20", State: "live"}}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 2
	space, tab := wallIDs(opts.RunID)
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "finished", Labels: map[string]string{"gv.run": opts.RunID}}},
		"t20": {
			{
				Address: "t20",
				State:   "live",
				Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
			},
		},
	}
	fakeApp.lsState = appLS{
		Spaces: []appSpace{{
			ID: space,
			Tabs: []appTab{{
				ID:        tab,
				Terminals: []appTerminal{{Terminal: "t20", Pane: "p1"}},
			}},
		}},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{
		Space: "sp-old",
		Tab:   "tb-old",
		Slots: []Slot{{Pane: "p0", Terminal: "t10"}},
	})
	require.NoError(t, err)
	assert.Equal(t, space, wall.Space)
	assert.Len(t, wall.Slots, 2)
	assert.Len(t, fakeHC.callsMatching("run"), 1)
}

func TestOpenWallStartsOverAnotherRunsWall(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t20", State: "live"}}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 1
	space, tab := wallIDs(opts.RunID)
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t10": {{Address: "t10", State: "live", Labels: map[string]string{"gv.run": "another-run"}}},
		"t20": {
			{
				Address: "t20",
				State:   "live",
				Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
			},
		},
	}
	fakeApp.lsState = appLS{
		Spaces: []appSpace{{
			ID: space,
			Tabs: []appTab{{
				ID:        tab,
				Terminals: []appTerminal{{Terminal: "t20", Pane: "p1"}},
			}},
		}},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{
		Space: "sp-old",
		Tab:   "tb-old",
		Slots: []Slot{{Pane: "p0", Terminal: "t10"}},
	})
	require.NoError(t, err)
	assert.Len(t, wall.Slots, 1)
	assert.Len(t, fakeHC.callsMatching("run"), 1)
}

func TestOpenWallStartsOverMissingFirstSlot(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t20", State: "live"}}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	opts.Slots = 1
	space, tab := wallIDs(opts.RunID)
	fakeHC.getsByAddr = map[string][]terminalInfo{
		"t20": {
			{
				Address: "t20",
				State:   "live",
				Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
			},
		},
	}
	fakeApp.lsState = appLS{
		Spaces: []appSpace{{
			ID: space,
			Tabs: []appTab{{
				ID:        tab,
				Terminals: []appTerminal{{Terminal: "t20", Pane: "p1"}},
			}},
		}},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{
		Space: "sp-old",
		Tab:   "tb-old",
		Slots: []Slot{{Pane: "p0", Terminal: "t10"}},
	})
	require.NoError(t, err)
	assert.Len(t, wall.Slots, 1)
	assert.Len(t, fakeHC.callsMatching("run"), 1)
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

func TestOpenWallReportsStartFailure(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{runErr: errors.New("no space to start")}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)

	_, err := OpenWall(context.Background(), opts, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open run wall")
	assert.Contains(t, err.Error(), "no space to start")
}

func TestOpenWallReportsMissingLabels(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{
		run:  terminalInfo{Address: "t10", State: "live"},
		gets: []terminalInfo{{Address: "t10", State: "live"}},
	}
	fakeApp := &wallFakeApp{}
	opts := wallTestOptions(fakeHC, fakeApp)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := OpenWall(ctx, opts, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no herdr labels")
	assert.Len(t, fakeHC.callsMatching("kill", "t10"), 1)
	assert.Len(t, fakeHC.callsMatching("rm", "t10"), 1)
}

func TestOpenWallCleansUpOnSplitFailure(t *testing.T) {
	t.Parallel()
	fakeHC := &wallFakeHC{
		run: terminalInfo{Address: "t10", State: "live"},
		gets: []terminalInfo{
			{Address: "t10", State: "live", Labels: map[string]string{"herdr.space": "sp", "herdr.tab": "tb"}},
		},
	}
	fakeApp := &wallFakeApp{
		lsState: appLS{
			Spaces: []appSpace{
				{ID: "sp", Tabs: []appTab{{ID: "tb", Terminals: []appTerminal{{Terminal: "t10", Pane: "p1"}}}}},
			},
		},
		splitErr: errors.New("pane gone"),
	}
	opts := wallTestOptions(fakeHC, fakeApp)

	_, err := OpenWall(context.Background(), opts, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pane gone")
	assert.Len(t, fakeHC.callsMatching("kill", "t10"), 1)
	assert.Len(t, fakeHC.callsMatching("rm", "t10"), 1)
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
	fakeHC := &wallFakeHC{run: terminalInfo{Address: "t10", State: "live"}}
	opts := WallOptions{
		Worktree:    "/tmp/work",
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Environ:     []string{"HERDR=1", "HC_TERMINAL_ID=t0"},
		CoreCommand: fakeHC.command,
	}

	_, err := OpenWall(context.Background(), opts, nil)
	require.ErrorIs(t, err, exec.ErrNotFound)
	assert.Empty(t, fakeHC.calls, "missing herdr-app must fail before starting slot 0")
}
