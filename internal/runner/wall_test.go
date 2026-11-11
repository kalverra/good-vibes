package runner

import (
	"context"
	"errors"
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
		if f.misses > 0 {
			f.misses--
			return nil, notFoundHC(args[1]), errors.New("exit status 3")
		}
		if f.getErr != nil {
			return nil, nil, f.getErr
		}
		if len(f.gets) == 0 {
			return nil, nil, errors.New("unexpected hc get")
		}
		reply := f.gets[0]
		if len(f.gets) > 1 {
			f.gets = f.gets[1:]
		}
		return jsonBytes(reply), nil, nil
	default:
		return nil, nil, errors.New("unexpected hc call")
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

func wallTestOptions(fake *wallFakeHC) WallOptions {
	return WallOptions{
		Worktree:    "/tmp/run-worktree",
		Project:     "/tmp/project",
		RunID:       "20261111-120000-live-run-view",
		Change:      "live-run-view",
		Watch:       []string{"good-vibes"},
		Environ:     []string{"HC_TERMINAL_ID=t16"},
		CoreCommand: fake.command,
	}
}

func TestOpenWallStartsWatchPane(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{run: terminalInfo{Address: "t9", State: "live"}}
	opts := wallTestOptions(fake)
	space, tab := wallIDs(opts.RunID)
	fake.gets = []terminalInfo{{
		Address: "t9",
		State:   "live",
		Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
	}}

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{Space: space, Tab: tab, Terminal: "t9"}, wall)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, []string{
		"run", "--bg", "--json", "--no-notify",
		"--name", "live-run-view-wall",
		"--cwd", "/tmp/run-worktree",
		"--label", "herdr.space=" + space,
		"--label", "herdr.tab=" + tab,
		"--label", "gv.run=" + opts.RunID,
		"--label", "gv.role=wall",
		"--label", "gv.change=live-run-view",
		"--", "good-vibes", "--dir", "/tmp/project", "watch", "live-run-view",
		"--run", opts.RunID, "--hold",
	}, run[0])
	assert.Len(t, fake.callsMatching("get", "t9"), 1)
}

func TestOpenWallReadsBackAdoptedIDs(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{run: terminalInfo{Address: "t9", State: "live"}}
	opts := wallTestOptions(fake)
	fake.gets = []terminalInfo{{
		Address: "t9",
		State:   "live",
		Labels:  map[string]string{"herdr.space": "sp-real", "herdr.tab": "tb-real", "gv.run": opts.RunID},
	}}

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{Space: "sp-real", Tab: "tb-real", Terminal: "t9"}, wall)
}

func TestOpenWallReusesLiveTerminal(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{}
	opts := wallTestOptions(fake)
	prev := &Wall{Space: "sp-real", Tab: "tb-real", Terminal: "t9"}
	fake.gets = []terminalInfo{{
		Address: "t9",
		State:   "live",
		Labels:  map[string]string{"herdr.space": "sp-real", "herdr.tab": "tb-real", "gv.run": opts.RunID},
	}}

	wall, err := OpenWall(context.Background(), opts, prev)
	require.NoError(t, err)
	assert.Equal(t, *prev, wall)
	assert.Empty(t, fake.callsMatching("run"), "a live wall is reused, not reopened")
}

func TestOpenWallStartsOverDeadTerminal(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{run: terminalInfo{Address: "t9", State: "live"}}
	opts := wallTestOptions(fake)
	space, tab := wallIDs(opts.RunID)
	fake.gets = []terminalInfo{
		{
			Address: "t8",
			State:   "finished",
			Labels:  map[string]string{"herdr.space": "sp-old", "herdr.tab": "tb-old", "gv.run": opts.RunID},
		},
		{
			Address: "t9",
			State:   "live",
			Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
		},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{Space: "sp-old", Tab: "tb-old", Terminal: "t8"})
	require.NoError(t, err)
	assert.Equal(t, Wall{Space: space, Tab: tab, Terminal: "t9"}, wall)
	assert.Len(t, fake.callsMatching("run"), 1)
}

func TestOpenWallStartsOverAnotherRunsWall(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{run: terminalInfo{Address: "t9", State: "live"}}
	opts := wallTestOptions(fake)
	space, tab := wallIDs(opts.RunID)
	fake.gets = []terminalInfo{
		{
			Address: "t8",
			State:   "live",
			Labels:  map[string]string{"herdr.space": "sp-old", "herdr.tab": "tb-old", "gv.run": "another-run"},
		},
		{
			Address: "t9",
			State:   "live",
			Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
		},
	}

	wall, err := OpenWall(context.Background(), opts, &Wall{Space: "sp-old", Tab: "tb-old", Terminal: "t8"})
	require.NoError(t, err)
	assert.Equal(t, Wall{Space: space, Tab: tab, Terminal: "t9"}, wall)
	assert.Len(t, fake.callsMatching("run"), 1)
}

func TestOpenWallStartsOverMissingTerminal(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{run: terminalInfo{Address: "t9", State: "live"}}
	opts := wallTestOptions(fake)
	space, tab := wallIDs(opts.RunID)
	fake.misses = 1
	fake.gets = []terminalInfo{{
		Address: "t9",
		State:   "live",
		Labels:  map[string]string{"herdr.space": space, "herdr.tab": tab, "gv.run": opts.RunID},
	}}

	wall, err := OpenWall(context.Background(), opts, &Wall{Space: "sp-old", Tab: "tb-old", Terminal: "t8"})
	require.NoError(t, err)
	assert.Equal(t, Wall{Space: space, Tab: tab, Terminal: "t9"}, wall)
	assert.Len(t, fake.callsMatching("run"), 1)
}

func TestOpenWallWithoutWatchCommandIsNoWall(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{}
	opts := wallTestOptions(fake)
	opts.Watch = nil

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{}, wall)
	assert.Empty(t, fake.calls)
}

func TestOpenWallOutsideDesktopAppIsNoWall(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{}
	opts := wallTestOptions(fake)
	opts.Environ = nil

	wall, err := OpenWall(context.Background(), opts, nil)
	require.NoError(t, err)
	assert.Equal(t, Wall{}, wall)
	assert.Empty(t, fake.calls)
}

func TestOpenWallReportsStartFailure(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{runErr: errors.New("no space to start")}
	opts := wallTestOptions(fake)

	_, err := OpenWall(context.Background(), opts, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open run wall")
	assert.Contains(t, err.Error(), "no space to start")
}

func TestOpenWallReportsMissingLabels(t *testing.T) {
	t.Parallel()
	fake := &wallFakeHC{
		run:  terminalInfo{Address: "t9", State: "live"},
		gets: []terminalInfo{{Address: "t9", State: "live"}},
	}
	opts := wallTestOptions(fake)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := OpenWall(ctx, opts, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no herdr labels")
}
