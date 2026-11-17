package runner

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// fakeProcesses scripts the process table the settle guard reads. Each call
// returns the next table; the last one repeats.
type fakeProcesses struct {
	mu     sync.Mutex
	tables []map[int]int
	calls  int
}

func (p *fakeProcesses) list(context.Context) (map[int]int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	table := p.tables[0]
	if len(p.tables) > 1 {
		p.tables = p.tables[1:]
	}
	return table, nil
}

// newWorker wraps the worker role. Its first turn starts a fresh agent, which
// the fake gives pid 100 and turn 1.
func newWorker(t *testing.T, runner *Runner) (harness.Adapter, string) {
	t.Helper()
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)
	return adapter, agentName("rate-limit-api", "worker", 2)
}

func runTurn(t *testing.T, adapter harness.Adapter, runner *Runner) harness.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := adapter.Run(ctx, harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "",
	})
	require.NoError(t, err)
	return result
}

func TestSettleWaitsForAgentThatWakesItself(t *testing.T) {
	t.Parallel()
	cases := map[string]fakeHCTerminal{
		"status goes back to working": {status: statusWorking},
		"turn counter moves":          {status: statusDone, turn: 3},
	}
	for name, wake := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := newFakeHC()
			runner := newCoreRunnerWith(t, fake, SettleOptions{
				Quiet: 100 * time.Millisecond,
				Poll:  time.Millisecond,
				Processes: func(context.Context) (map[int]int, error) {
					return map[int]int{}, nil
				},
			})
			adapter, agent := newWorker(t, runner)
			fake.sendStatus = statusDone
			fake.mu.Lock()
			// The prompt reports the turn done, and the first look after it
			// shows the agent awake again. The wake cannot be scripted behind a
			// poll: the quiet window races it, so a busy machine settles the
			// turn before the agent wakes.
			fake.sendWait = &waitResult{Ended: true, Reason: "status", Status: statusDone, Turn: 1}
			fake.getScript[agent] = []fakeHCTerminal{wake}
			fake.waitResults = []waitResult{{Ended: true, Reason: "status", Status: statusDone}}
			fake.mu.Unlock()

			result := runTurn(t, adapter, runner)
			assert.False(t, result.Blocked)
			assert.Len(t, fake.callsMatching("wait"), 1, "the woken turn is waited out")
		})
	}
}

func TestSettleWaitsForBackgroundProcess(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	processes := &fakeProcesses{tables: []map[int]int{
		{100: 1, 101: 100},                     // before the prompt: an MCP helper
		{100: 1, 101: 100, 200: 100, 201: 200}, // a background test run
		{100: 1, 101: 100, 200: 100, 201: 200},
		{100: 1, 101: 100}, // the job exits; the helper stays
	}}
	runner := newCoreRunnerWith(t, fake, SettleOptions{
		Quiet:     5 * time.Millisecond,
		Poll:      time.Millisecond,
		Processes: processes.list,
	})
	adapter, _ := newWorker(t, runner)
	fake.sendStatus = statusDone

	result := runTurn(t, adapter, runner)
	assert.False(t, result.Blocked)
	processes.mu.Lock()
	defer processes.mu.Unlock()
	assert.GreaterOrEqual(t, processes.calls, 4, "the guard kept checking until the job exited")
}

func TestSettleGivesUpOnLeftoverProcess(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	processes := &fakeProcesses{tables: []map[int]int{
		{100: 1},
		{100: 1, 300: 100},
	}}
	var stderr strings.Builder
	runner := newCoreRunnerWith(t, fake, SettleOptions{
		Quiet:           5 * time.Millisecond,
		Poll:            time.Millisecond,
		BackgroundLimit: 20 * time.Millisecond,
		Processes:       processes.list,
	})
	runner.opts.Stderr = &stderr
	runner.host.(*coreHost).guard.stderr = &stderr
	adapter, _ := newWorker(t, runner)
	fake.sendStatus = statusDone

	result := runTurn(t, adapter, runner)
	assert.False(t, result.Blocked)
	assert.Contains(t, stderr.String(), "left processes 300 running")
}

func TestSettleIgnoresProcessesWithoutBaseline(t *testing.T) {
	t.Parallel()
	guard := newSettleGuard(SettleOptions{
		Processes: func(context.Context) (map[int]int, error) {
			return map[int]int{100: 1, 101: 100}, nil
		},
	}, nil)
	assert.Empty(t, guard.pending(context.Background(), "agent", 100))
	guard.remember(context.Background(), "agent", 100)
	assert.Empty(t, guard.pending(context.Background(), "agent", 100))
}

func TestWaitKeepsGoingWhenEndedWhileWorking(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusWorking, runner.worktree)
	fake.waitResults = []waitResult{
		{Ended: true, Reason: "status", Status: statusWorking},
		{Ended: true, Reason: "status", Status: statusDone},
	}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	result, err := adapter.Run(ctx, harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("wait"), 2)
}

func TestParsePS(t *testing.T) {
	t.Parallel()
	out := []byte("  1     0\n 100     1\nbad line\n 200   100\n")
	assert.Equal(t, map[int]int{1: 0, 100: 1, 200: 100}, parsePS(out))
}

// fakeSettleHost scripts the states the guard sees. The last state repeats.
type fakeSettleHost struct {
	mu        sync.Mutex
	gets      []agentInfo
	waits     []agentInfo
	waitCalls int
}

func (h *fakeSettleHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.gets) == 0 {
		return agentInfo{}, false, nil
	}
	info := h.gets[0]
	if len(h.gets) > 1 {
		h.gets = h.gets[1:]
	}
	return info, true, nil
}

func (h *fakeSettleHost) waitTurn(context.Context, string) (agentInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waitCalls++
	if len(h.waits) == 0 {
		return agentInfo{}, nil
	}
	info := h.waits[0]
	if len(h.waits) > 1 {
		h.waits = h.waits[1:]
	}
	return info, nil
}

// fakeTurnEnder scripts a harness turn-end record.
type fakeTurnEnder struct {
	mu      sync.Mutex
	ended   bool
	ok      bool
	err     error
	calls   int
	dir     string
	session string
	since   time.Time
}

func (e *fakeTurnEnder) TurnEnded(dir, session string, since time.Time) (bool, bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	e.dir, e.session, e.since = dir, session, since
	return e.ended, e.ok, e.err
}

func (e *fakeTurnEnder) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls
}

// noProcesses is the process table for tests that only exercise timing.
func noProcesses(context.Context) (map[int]int, error) {
	return map[int]int{}, nil
}

func TestSettleConfirmsFromHarnessRecord(t *testing.T) {
	t.Parallel()
	ender := &fakeTurnEnder{ended: true, ok: true}
	guard := newSettleGuard(SettleOptions{
		Quiet:     2 * time.Second,
		Confirmed: 30 * time.Millisecond,
		Poll:      time.Millisecond,
		Processes: noProcesses,
	}, nil)
	guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
	host := &fakeSettleHost{gets: []agentInfo{{Status: statusIdle, PID: 100}}}

	start := time.Now()
	info, err := guard.settle(context.Background(), host, "agent", agentInfo{
		Status: statusIdle,
		PID:    100,
	})
	require.NoError(t, err)
	elapsed := time.Since(start)
	assert.Equal(t, statusIdle, info.Status)
	assert.GreaterOrEqual(t, elapsed, 30*time.Millisecond, "the confirmed window still applies")
	assert.Less(t, elapsed, time.Second, "a confirmed turn skips the 15s fallback")
	assert.Positive(t, ender.count())
}

func TestSettleFallsBackWithoutConfirmation(t *testing.T) {
	t.Parallel()
	cases := map[string]*fakeTurnEnder{
		"record says nothing": {ended: false, ok: false},
		"record says not yet": {ended: false, ok: true},
	}
	for name, ender := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			guard := newSettleGuard(SettleOptions{
				Quiet:     60 * time.Millisecond,
				Confirmed: 5 * time.Millisecond,
				Poll:      time.Millisecond,
				Processes: noProcesses,
			}, nil)
			guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
			host := &fakeSettleHost{gets: []agentInfo{{Status: statusIdle, PID: 100}}}

			start := time.Now()
			_, err := guard.settle(context.Background(), host, "agent", agentInfo{
				Status: statusIdle,
				PID:    100,
			})
			require.NoError(t, err)
			assert.GreaterOrEqual(t, time.Since(start), 60*time.Millisecond)
		})
	}
}

func TestSettleWarnsOnceWhenConfirmationFails(t *testing.T) {
	t.Parallel()
	ender := &fakeTurnEnder{err: errors.New("boom")}
	var stderr strings.Builder
	guard := newSettleGuard(SettleOptions{
		Quiet:     40 * time.Millisecond,
		Confirmed: 5 * time.Millisecond,
		Poll:      time.Millisecond,
		Processes: noProcesses,
	}, &stderr)
	guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
	host := &fakeSettleHost{gets: []agentInfo{{Status: statusIdle, PID: 100}}}

	_, err := guard.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, PID: 100})
	require.NoError(t, err)
	assert.Equal(t, 1, ender.count(), "a failed read is not tried again this turn")

	guard.registerTurn("agent", ender, "/repo", "pin-2", time.Now())
	assert.False(t, guard.confirms("agent"))
	assert.Equal(t, 1, ender.count(), "the agent keeps the fallback window for the run")
	assert.Equal(t, 1, strings.Count(stderr.String(), "cannot confirm agent turn"))
}

// timedSettleHost stays idle until wakeAt, then reports one working state
// before settling again.
type timedSettleHost struct {
	mu        sync.Mutex
	wakeAt    time.Time
	woke      bool
	waitCalls int
}

func (h *timedSettleHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.woke && !time.Now().Before(h.wakeAt) {
		h.woke = true
		return agentInfo{Status: statusWorking, PID: 100}, true, nil
	}
	return agentInfo{Status: statusIdle, PID: 100}, true, nil
}

func (h *timedSettleHost) waitTurn(context.Context, string) (agentInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waitCalls++
	return agentInfo{Status: statusIdle, PID: 100}, nil
}

func TestSettleWakeRestartsConfirmedWindow(t *testing.T) {
	t.Parallel()
	ender := &fakeTurnEnder{ended: true, ok: true}
	guard := newSettleGuard(SettleOptions{
		Quiet:     2 * time.Second,
		Confirmed: 100 * time.Millisecond,
		Poll:      2 * time.Millisecond,
		Processes: noProcesses,
	}, nil)
	guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
	host := &timedSettleHost{wakeAt: time.Now().Add(50 * time.Millisecond)}

	start := time.Now()
	info, err := guard.settle(context.Background(), host, "agent", agentInfo{
		Status: statusIdle,
		PID:    100,
	})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Equal(t, 1, host.waitCalls, "the woken turn is waited out")
	assert.GreaterOrEqual(t, time.Since(start), 130*time.Millisecond,
		"the confirmed window starts again after the wake")
}

func TestSettleKeepsProcessesInBothWindows(t *testing.T) {
	t.Parallel()
	cases := map[string]*fakeTurnEnder{
		"confirmed":   {ended: true, ok: true},
		"unconfirmed": {ended: false, ok: true},
	}
	for name, ender := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			processes := &fakeProcesses{tables: []map[int]int{
				{100: 1},                     // baseline: an MCP helper
				{100: 1, 200: 100, 201: 200}, // a background job starts
				{100: 1, 200: 100, 201: 200},
				{100: 1}, // the job exits
			}}
			guard := newSettleGuard(SettleOptions{
				Quiet:     40 * time.Millisecond,
				Confirmed: 10 * time.Millisecond,
				Poll:      time.Millisecond,
				Processes: processes.list,
			}, nil)
			guard.remember(context.Background(), "agent", 100)
			guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
			host := &fakeSettleHost{gets: []agentInfo{{Status: statusIdle, PID: 100}}}

			_, err := guard.settle(context.Background(), host, "agent", agentInfo{
				Status: statusIdle,
				PID:    100,
			})
			require.NoError(t, err)
			processes.mu.Lock()
			defer processes.mu.Unlock()
			assert.GreaterOrEqual(t, processes.calls, 4, "the job holds the turn open")
		})
	}
}

func TestSettleReturnsAtOnceWhenBlocked(t *testing.T) {
	t.Parallel()
	ender := &fakeTurnEnder{ended: true, ok: true}
	guard := newSettleGuard(SettleOptions{
		Quiet:     2 * time.Second,
		Confirmed: time.Second,
		Poll:      time.Millisecond,
		Processes: noProcesses,
	}, nil)
	guard.registerTurn("agent", ender, "/repo", "pin-1", time.Now())
	host := &fakeSettleHost{gets: []agentInfo{{Status: statusBlocked, PID: 100}}}

	start := time.Now()
	info, err := guard.settle(context.Background(), host, "agent", agentInfo{
		Status: statusIdle,
		PID:    100,
	})
	require.NoError(t, err)
	assert.Equal(t, statusBlocked, info.Status)
	assert.Less(t, time.Since(start), time.Second)
	assert.Zero(t, ender.count(), "a blocked agent is not confirmed")
}

// recordingTurnAdapter is a hosted harness that reads its own spend and turn
// record, like OpenCode.
type recordingTurnAdapter struct {
	fakeAdapter
	mu      sync.Mutex
	calls   int
	dir     string
	session string
	since   time.Time
}

func (a *recordingTurnAdapter) SessionUsage(string, string) (map[string]harness.Usage, string, error) {
	return nil, "ses-1", nil
}

func (a *recordingTurnAdapter) TurnEnded(dir, session string, since time.Time) (bool, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls++
	a.dir, a.session, a.since = dir, session, since
	return false, false, nil
}

func (a *recordingTurnAdapter) turn() (int, string, string, time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.calls, a.dir, a.session, a.since
}

func TestPromptRegistersTurnConfirmation(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunnerWith(t, fake, SettleOptions{
		Quiet:     5 * time.Millisecond,
		Confirmed: 5 * time.Millisecond,
		Poll:      time.Millisecond,
		Processes: noProcesses,
	})
	var pins []string
	inner := &recordingTurnAdapter{}
	inner.fakeAdapter = fakeAdapter{name: "opencode", pins: &pins}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	before := time.Now()
	runTurn(t, adapter, runner)
	calls, dir, session, since := inner.turn()
	require.Positive(t, calls)
	assert.Equal(t, runner.worktree, dir)
	require.Len(t, pins, 1)
	assert.Equal(t, pins[0], session)
	assert.False(t, since.Before(before), "the guard records the prompt's send time")
}
