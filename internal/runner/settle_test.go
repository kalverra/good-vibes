package runner

import (
	"context"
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
			// The quiet window has to outlast the polls that consume the
			// scripted wake, or a busy machine settles the turn before the
			// agent wakes.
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
			// The turn ends, stays settled for a poll, then a timer wakes it.
			fake.getScript[agent] = []fakeHCTerminal{{status: statusDone}, {status: statusDone}, wake}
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
