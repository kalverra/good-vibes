package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// fakeHC answers the herdr-core commands the runner uses.
type fakeHC struct {
	mu          sync.Mutex
	calls       [][]string
	terminal    string
	terminals   map[string]fakeHCTerminal
	startStatus string
	sendStatus  string
	sendWait    *waitResult
	waitResults []waitResult
	readText    string
	runErr      error
	sendErr     *coreError
	readErr     error
}

// fakeHCTerminal is one child terminal's state.
type fakeHCTerminal struct {
	kind   string
	status string
	cwd    string
	state  string
}

func newFakeHC() *fakeHC {
	return &fakeHC{
		terminal:  "t16",
		terminals: map[string]fakeHCTerminal{},
	}
}

func (f *fakeHC) addAgent(name, kind, status, cwd string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.terminals[name] = fakeHCTerminal{
		kind:   kind,
		status: status,
		cwd:    cwd,
		state:  "live",
	}
}

// finish marks an agent's terminal as exited, which hc reports as finished.
func (f *fakeHC) finish(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	terminal := f.terminals[name]
	terminal.state = "finished"
	terminal.status = ""
	f.terminals[name] = terminal
}

func (f *fakeHC) command(_ context.Context, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))

	switch args[0] {
	case "get":
		name := args[1]
		terminal, ok := f.terminals[name]
		if !ok {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{
					"kind":    "not_found",
					"message": "no terminal \"" + name + "\"",
				},
			}), errors.New("exit status 3")
		}
		return f.terminalJSON(name, terminal), nil, nil
	case "run":
		if f.runErr != nil {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{"kind": "spawn_failed", "message": f.runErr.Error()},
			}), errors.New("exit status 1")
		}
		name := flagValue(args, "--name")
		status := f.startStatus
		if status == "" {
			status = statusIdle
		}
		terminal := fakeHCTerminal{
			kind:   labelValue(args, "gv.harness"),
			status: status,
			cwd:    flagValue(args, "--cwd"),
			state:  "live",
		}
		f.terminals[name] = terminal
		return f.terminalJSON(name, terminal), nil, nil
	case "send":
		if f.sendErr != nil {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{
					"kind":    f.sendErr.Kind,
					"message": f.sendErr.Message,
				},
			}), errors.New("exit status 9")
		}
		name := args[len(args)-2]
		terminal := f.terminals[name]
		if f.sendStatus != "" {
			terminal.status = f.sendStatus
			f.terminals[name] = terminal
		}
		wait := waitResult{
			Ended:    true,
			Reason:   "status",
			Status:   terminal.status,
			Terminal: name,
		}
		if f.sendWait != nil {
			wait = *f.sendWait
		}
		return jsonBytes(map[string]any{
			"started": true,
			"status":  terminal.status,
			"turn":    1,
			"wait":    wait,
		}), nil, nil
	case "wait":
		name := args[1]
		wait := f.nextWait(name)
		return jsonBytes(wait), nil, nil
	case "read":
		if f.readErr != nil {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{"kind": "not_found", "message": f.readErr.Error()},
			}), errors.New("exit status 3")
		}
		return []byte(f.readText), nil, nil
	default:
		return nil, nil, fmt.Errorf("unexpected hc call: %v", args)
	}
}

// nextWait returns the next scripted wait, or a settled terminal's status.
func (f *fakeHC) nextWait(name string) waitResult {
	if len(f.waitResults) == 0 {
		return waitResult{
			Ended:    true,
			Reason:   "status",
			Status:   f.terminals[name].status,
			Terminal: name,
		}
	}
	wait := f.waitResults[0]
	f.waitResults = f.waitResults[1:]
	if wait.Terminal == "" {
		wait.Terminal = name
	}
	return wait
}

// terminalJSON renders a terminal the way `hc get --json` does.
func (f *fakeHC) terminalJSON(name string, terminal fakeHCTerminal) []byte {
	state := terminal.state
	if state == "" {
		state = "live"
	}
	labels := map[string]string{}
	if terminal.kind != "" {
		labels["gv.harness"] = terminal.kind
	}
	body := map[string]any{
		"address": "t-" + name,
		"name":    name,
		"cwd":     terminal.cwd,
		"state":   state,
		"labels":  labels,
	}
	if terminal.status != "" {
		body["status"] = map[string]any{"state": terminal.status}
	}
	return jsonBytes(body)
}

func (f *fakeHC) callsMatching(prefix ...string) [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]string
	for _, call := range f.calls {
		if len(call) < len(prefix) {
			continue
		}
		if assert.ObjectsAreEqual(prefix, call[:len(prefix)]) {
			out = append(out, call)
		}
	}
	return out
}

func labelValue(args []string, key string) string {
	for i, arg := range args {
		if arg != "--label" || i+1 >= len(args) {
			continue
		}
		name, value, ok := strings.Cut(args[i+1], "=")
		if ok && name == key {
			return value
		}
	}
	return ""
}

// newCoreRunner builds a runner that talks to the fake hc.
func newCoreRunner(t *testing.T, fake *fakeHC) *Runner {
	t.Helper()
	worktree := t.TempDir()
	fake.mu.Lock()
	fake.terminals[fake.terminal] = fakeHCTerminal{
		status: statusIdle,
		cwd:    worktree,
		state:  "live",
	}
	fake.mu.Unlock()

	runner, err := New(Options{
		Worktree:    worktree,
		RunID:       "run-1",
		Change:      "rate-limit-api",
		Environ:     []string{"HC_TERMINAL_ID=" + fake.terminal},
		CoreCommand: fake.command,
		Stderr:      &strings.Builder{},
	})
	require.NoError(t, err)
	return runner
}

func TestCoreTurnStartsChildAndPrompts(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.readText = "worker output"
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", args: []string{"--model", "top"}}, "worker")
	require.NoError(t, err)

	var log strings.Builder
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:         runner.worktree,
		Prompt:      "apply the change",
		Model:       "top",
		Permissions: harness.Edit,
		Stdout:      &log,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.False(t, result.Prompted)
	assert.Equal(t, agentName("worker", "run-1"), result.Agent)

	name := agentName("worker", "run-1")
	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, []string{
		"run", "--bg", "--json",
		"--name", name,
		"--cwd", runner.worktree,
		"--label", "gv.run=run-1",
		"--label", "gv.harness=claude",
		"--label", "gv.role=worker",
		"--label", "gv.change=rate-limit-api",
		"--", "claude", "--model", "top",
	}, run[0])
	assert.Empty(t, fake.callsMatching("pane"), "core agents need no pane split")
	assert.Empty(t, labelValue(run[0], "gv.team"), "a sequential role has no team")

	send := fake.callsMatching("send")
	require.Len(t, send, 1)
	assert.Equal(t, "apply the change", send[0][len(send[0])-1])

	read := fake.callsMatching("read")
	require.Len(t, read, 1)
	assert.Equal(t, []string{"read", name, "--lines", "400"}, read[0])
	assert.Contains(t, log.String(), "worker output")
}

func TestCoreLaneAgentLabelsTeam(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", args: []string{"--model", "top"}}, "worker-p3")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, agentName("worker-p3", "run-1"), flagValue(run[0], "--name"))
	assert.Equal(t, "worker", labelValue(run[0], "gv.role"))
	assert.Equal(t, "p3", labelValue(run[0], "gv.team"))
	assert.Equal(t, "rate-limit-api", labelValue(run[0], "gv.change"))
}

func TestCoreLaneReviewerLabelsBaseRole(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "reviewer-2-p4")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, agentName("reviewer-2-p4", "run-1"), flagValue(run[0], "--name"))
	assert.Equal(t, "reviewer-2", labelValue(run[0], "gv.role"))
	assert.Equal(t, "p4", labelValue(run[0], "gv.team"))
}

func TestCoreResumeSettlesLiveAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.readText = "finished output"
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "claude", statusWorking, runner.worktree)
	fake.waitResults = []waitResult{{
		Ended:  true,
		Reason: "status",
		Status: statusIdle,
	}}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	var log strings.Builder
	result, err := adapter.Run(ctx, harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true, Stdout: &log,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.False(t, result.Prompted)
	assert.Empty(t, fake.callsMatching("run"), "a live agent is reused")
	assert.Empty(t, fake.callsMatching("send"), "a resumed turn is not sent again")
	wait := fake.callsMatching("wait")
	require.Len(t, wait, 1)
	assert.Contains(t, log.String(), "finished output")
}

func TestCoreRejectsWrongHarness(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "opencode", statusIdle, runner.worktree)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "runs opencode, not claude")

	fake.addAgent(name, "claude", statusIdle, t.TempDir())
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "works in")
}

func TestCoreStartupDialogBlocks(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.startStatus = statusBlocked
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the prompt never reached the agent")
	assert.Empty(t, fake.callsMatching("send"))
}

func TestCoreBlockedDuringSettle(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "claude", statusWorking, runner.worktree)
	fake.waitResults = []waitResult{{
		Ended:  true,
		Reason: "status",
		Status: statusBlocked,
	}}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "still blocked")
	assert.Contains(t, err.Error(), "answer it, then resume")
	assert.Empty(t, fake.callsMatching("send"), "a blocked settle stops before the prompt")
}

func TestCoreResumePendingBlockedDuringSettle(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "claude", statusWorking, runner.worktree)
	fake.waitResults = []waitResult{{
		Ended:  true,
		Reason: "status",
		Status: statusBlocked,
	}}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.True(t, result.Prompted, "the prior turn was already submitted")
	assert.Empty(t, fake.callsMatching("send"))
}

func TestCoreFinishedAgentStartsFresh(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "claude", statusDone, runner.worktree)
	fake.finish(name)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("run"), 1, "a finished agent is not found, so a new one starts")
}

func TestCoreNotStartedWithBlockedStatus(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendStatus = statusBlocked
	fake.sendWait = &waitResult{Ended: true, Reason: "not_started"}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.True(t, result.Prompted, "the prompt was submitted even though it did not start")
}

func TestCoreNotStartedWithOtherStatus(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendWait = &waitResult{Ended: true, Reason: "not_started"}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "did not start the turn")
	assert.Contains(t, err.Error(), "inspect it and resume")
}

func TestCoreBlockedAgentBeforePrompt(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("worker", "run-1")
	fake.addAgent(name, "claude", statusBlocked, runner.worktree)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the prompt never reached the agent")
	assert.Empty(t, fake.callsMatching("send"))
	assert.Empty(t, fake.callsMatching("wait"), "a blocked agent is not settled")

	// Answering the dialog leaves the agent idle; the next turn sends the
	// prompt instead of blocking again.
	fake.mu.Lock()
	terminal := fake.terminals[name]
	terminal.status = statusIdle
	fake.terminals[name] = terminal
	fake.mu.Unlock()

	result, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("send"), 1)
}

func TestCoreSendBlockedRefusalIsUnpromptedBlock(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendErr = &coreError{
		Kind:    statusBlocked,
		Message: "t16 is blocked (permission)",
	}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the refused prompt never reached the agent")
	assert.Equal(t, agentName("worker", "run-1"), result.Agent)

	// Answering the dialog clears the refusal; the next turn sends the prompt.
	fake.mu.Lock()
	fake.sendErr = nil
	fake.mu.Unlock()

	result, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("send"), 2)
}

func TestCoreErrorStatus(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendStatus = statusError
	fake.sendWait = &waitResult{Ended: true, Reason: "status", Status: statusError}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reported an error")
	assert.Contains(t, err.Error(), "inspect it and resume")
}

func TestCoreTimeoutCheckins(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendWait = &waitResult{
		Ended:  false,
		Reason: "timeout",
		Status: statusWorking,
	}
	fake.waitResults = []waitResult{
		{Ended: false, Reason: "timeout", Status: statusWorking},
		{Ended: true, Reason: "status", Status: statusIdle},
	}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	result, err := adapter.Run(ctx, harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("send"), 1)
	assert.Len(t, fake.callsMatching("wait"), 2, "each check-in is followed by another wait")
}

func TestCoreReadTranscript(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.readText = "screen text"
	runner := newCoreRunner(t, fake)

	text, err := runner.host.read(context.Background(), "gv-w-abc123", 25)
	require.NoError(t, err)
	assert.Equal(t, "screen text", text)
	assert.Equal(t, [][]string{
		{"read", "gv-w-abc123", "--lines", "25"},
	}, fake.callsMatching("read"))
}
