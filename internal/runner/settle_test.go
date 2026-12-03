package runner

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// newWorker wraps the worker role. Its first turn starts a fresh agent, which
// the fake gives pid 100 and turn 1.
func newWorker(t *testing.T, runner *Runner) (harness.Adapter, string) {
	t.Helper()
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)
	return adapter, agentName("rate-limit-api", "worker", 2)
}

// scriptedHost plays a script of agent states. The last state repeats.
type scriptedHost struct {
	mu        sync.Mutex
	gets      []agentInfo
	waits     []agentInfo
	getCalls  int
	waitCalls int
	last      agentInfo
}

func (h *scriptedHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.getCalls++
	if len(h.gets) > 0 {
		h.last = h.gets[0]
		h.gets = h.gets[1:]
	}
	return h.last, true, nil
}

func (h *scriptedHost) waitTurn(context.Context, string) (agentInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.waitCalls++
	if len(h.waits) > 0 {
		h.last = h.waits[0]
		h.waits = h.waits[1:]
	}
	return h.last, nil
}

// writeTurnFile writes one turn file.
func writeTurnFile(t *testing.T, path, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o600))
}

// TestTurnEndSettlesOnDoneFileAfterOnePoll pins the fast path: the done file
// plus one confirming poll ends the turn, with no quiet window.
func TestTurnEndSettlesOnDoneFileAfterOnePoll(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "finished\n")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &scriptedHost{gets: []agentInfo{{Status: statusIdle, Turn: 2}}}

	start := time.Now()
	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 2})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Equal(t, 1, host.getCalls, "one poll confirms the done file")
	assert.Less(t, time.Since(start), time.Second, "no 2s or 15s window")
}

// TestTurnEndEndsOnBlockRequest pins that the block request ends the turn even
// with no done file, so the lane can read it and report a block.
func TestTurnEndEndsOnBlockRequest(t *testing.T) {
	t.Parallel()
	block := filepath.Join(t.TempDir(), "turn.json")
	writeTurnFile(t, block, `{"question":"Which?"}`)
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Block: block})
	host := &scriptedHost{gets: []agentInfo{{Status: statusIdle, Turn: 1}}}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 1})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Zero(t, host.getCalls, "the request file ends the turn at once")
}

// TestTurnEndReturnsAtOnceWhenBlocked pins that a blocked status wins over
// either file.
func TestTurnEndReturnsAtOnceWhenBlocked(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "finished\n")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &scriptedHost{}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusBlocked})
	require.NoError(t, err)
	assert.Equal(t, statusBlocked, info.Status)
	assert.Zero(t, host.getCalls)
	assert.Zero(t, host.waitCalls)
}

// TestTurnEndWaitsForAgentThatWakesAfterDoneFile pins the confirming poll: a
// done file followed by work does not end the turn until the next idle state.
func TestTurnEndWaitsForAgentThatWakesAfterDoneFile(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "finished\n")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &scriptedHost{
		gets:  []agentInfo{{Status: statusWorking, Turn: 2}, {Status: statusIdle, Turn: 2}},
		waits: []agentInfo{{Status: statusIdle, Turn: 2}},
	}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 1})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Equal(t, 1, host.waitCalls, "the woken turn is waited out")
	assert.Equal(t, 2, host.getCalls)
}

// TestTurnEndWaitsForMovedTurnAfterDoneFile pins a wake the status does not
// show: a moved turn counter still waits for that turn.
func TestTurnEndWaitsForMovedTurnAfterDoneFile(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "finished\n")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &scriptedHost{
		gets:  []agentInfo{{Status: statusIdle, Turn: 3}, {Status: statusIdle, Turn: 3}},
		waits: []agentInfo{{Status: statusIdle, Turn: 3}},
	}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 2})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Equal(t, 1, host.waitCalls)
}

// TestTurnEndFallsBackWithoutRegistration pins the no-file host: it settles at
// the first idle state, as the multiplexer does.
func TestTurnEndFallsBackWithoutRegistration(t *testing.T) {
	t.Parallel()
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	host := &scriptedHost{}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 1})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.Zero(t, host.getCalls)
}

// pollingHost writes the done file after a set number of gets.
type pollingHost struct {
	mu      sync.Mutex
	path    string
	writeAt int
	gets    int
}

func (h *pollingHost) get(context.Context, string) (agentInfo, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.gets++
	if h.gets >= h.writeAt {
		_ = os.WriteFile(h.path, []byte("finished\n"), 0o600)
	}
	return agentInfo{Status: statusIdle, Turn: 1}, true, nil
}

func (h *pollingHost) waitTurn(context.Context, string) (agentInfo, error) {
	return agentInfo{Status: statusIdle, Turn: 1}, nil
}

// TestTurnEndWaitsForDoneFile pins that an idle agent without a file holds the
// turn open until the file appears.
func TestTurnEndWaitsForDoneFile(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &pollingHost{path: done, writeAt: 3}

	info, err := end.settle(context.Background(), host, "agent", agentInfo{Status: statusIdle, Turn: 1})
	require.NoError(t, err)
	assert.Equal(t, statusIdle, info.Status)
	assert.GreaterOrEqual(t, host.gets, 3, "the loop kept polling until the file appeared")
}

// TestTurnEndHonorsContext pins that the call deadline ends the wait with its
// own error.
func TestTurnEndHonorsContext(t *testing.T) {
	t.Parallel()
	done := filepath.Join(t.TempDir(), "turn.done")
	end := newTurnEnd(SettleOptions{Poll: time.Millisecond})
	end.expectTurn("agent", harness.TurnFiles{Done: done})
	host := &scriptedHost{last: agentInfo{Status: statusIdle, Turn: 1}}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := end.settle(ctx, host, "agent", agentInfo{Status: statusIdle, Turn: 1})
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// TestPromptWritesDoneInstructionsAndClearsStaleFile pins the prompt path: the
// runner clears an old file, names the file in the prompt, and settles when the
// agent writes a new one.
func TestPromptWritesDoneInstructionsAndClearsStaleFile(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "stale\n")
	existedAtSend := true
	fake.mu.Lock()
	fake.onSend = func(string) {
		_, err := os.Stat(done)
		existedAtSend = err == nil
		require.NoError(t, os.WriteFile(done, []byte("fresh\n"), 0o600))
	}
	fake.mu.Unlock()
	adapter, _ := newWorker(t, runner)

	var log strings.Builder
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "go",
		Turn: harness.TurnFiles{
			Done:  done,
			Block: filepath.Join(t.TempDir(), "turn.json"),
		},
		Stdout: &log,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.False(t, existedAtSend, "the stale done file is cleared before the prompt")
	body, err := os.ReadFile(done) //nolint:gosec // test temp file
	require.NoError(t, err)
	assert.Equal(t, "fresh\n", string(body))

	send := fake.callsMatching("send")
	require.Len(t, send, 1)
	prompt := send[0][len(send[0])-1]
	assert.Contains(t, prompt, "## When the turn is done")
	assert.Contains(t, prompt, done)
}

// TestResumeSettlesDoneFileWithoutPrompting pins that a done file the agent
// wrote before the run stopped settles the pending turn without clearing it or
// sending the prompt again.
func TestResumeSettlesDoneFileWithoutPrompting(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.readText = "done output"
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusIdle, runner.worktree)
	done := filepath.Join(t.TempDir(), "turn.done")
	writeTurnFile(t, done, "finished\n")
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	var log strings.Builder
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:           runner.worktree,
		Prompt:        "go",
		ResumePending: true,
		Turn:          harness.TurnFiles{Done: done},
		Stdout:        &log,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Empty(t, fake.callsMatching("send"), "a pending turn is never prompted again")
	assert.Empty(t, fake.callsMatching("wait"), "the done file already ended the turn")
	assert.FileExists(t, done, "a resume does not clear the file")
	assert.Contains(t, log.String(), "done output")
}
