package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// fakeHerdr answers the herdr commands the runner uses.
type fakeHerdr struct {
	mu           sync.Mutex
	calls        [][]string
	agents       map[string]fakeAgent
	panes        map[string]string
	nextPane     int
	promptStatus string
	waitStatuses []string
	readText     string
	failList     bool
	splitErr     error
	startErr     error
	promptErr    error
	readErr      error
}

type fakeAgent struct {
	Kind   string
	Status string
	Cwd    string
	Pane   string
}

func newFakeHerdr() *fakeHerdr {
	return &fakeHerdr{
		agents: map[string]fakeAgent{},
		panes:  map[string]string{},
	}
}

func (f *fakeHerdr) command(args ...string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, append([]string(nil), args...))

	group, sub := args[0], ""
	if len(args) > 1 {
		sub = args[1]
	}
	switch group + " " + sub {
	case "agent list":
		if f.failList {
			return nil, errors.New("herdr server is not running")
		}
		return jsonResult(map[string]any{"type": "agent_list", "agents": []any{}}), nil
	case "agent get":
		name := args[2]
		agent, ok := f.agents[name]
		if !ok {
			return jsonBytes(map[string]any{
				"error": map[string]any{
					"code":    "agent_not_found",
					"message": "agent target " + name + " not found",
				},
			}), nil
		}
		return jsonResult(map[string]any{"type": "agent_info", "agent": agentMap(name, agent)}), nil
	case "pane split":
		if f.splitErr != nil {
			return nil, f.splitErr
		}
		f.nextPane++
		pane := fmt.Sprintf("w1:p%d", f.nextPane+10)
		cwd := flagValue(args, "--cwd")
		f.panes[pane] = cwd
		return jsonResult(map[string]any{
			"type": "pane_info",
			"pane": map[string]any{"pane_id": pane, "cwd": cwd},
		}), nil
	case "agent start":
		if f.startErr != nil {
			return nil, f.startErr
		}
		name := args[2]
		pane := flagValue(args, "--pane")
		f.agents[name] = fakeAgent{
			Kind:   flagValue(args, "--kind"),
			Status: statusIdle,
			Cwd:    f.panes[pane],
			Pane:   pane,
		}
		return jsonResult(map[string]any{
			"type":  "agent_started",
			"agent": agentMap(name, f.agents[name]),
		}), nil
	case "agent prompt":
		if f.promptErr != nil {
			return nil, f.promptErr
		}
		name := args[2]
		agent := f.agents[name]
		agent.Status = f.promptStatus
		if agent.Status == "" {
			agent.Status = statusIdle
		}
		f.agents[name] = agent
		return jsonResult(map[string]any{
			"type":  "agent_prompted",
			"agent": agentMap(name, agent),
		}), nil
	case "agent wait":
		name := args[2]
		agent := f.agents[name]
		agent.Status = statusIdle
		if len(f.waitStatuses) > 0 {
			agent.Status = f.waitStatuses[0]
			f.waitStatuses = f.waitStatuses[1:]
		}
		f.agents[name] = agent
		return jsonResult(map[string]any{"type": "wait_matched"}), nil
	case "agent read":
		if f.readErr != nil {
			return nil, f.readErr
		}
		return []byte(f.readText), nil
	case "pane close":
		delete(f.panes, args[2])
		for name, agent := range f.agents {
			if agent.Pane == args[2] {
				delete(f.agents, name)
			}
		}
		return jsonResult(map[string]any{"type": "pane_closed"}), nil
	default:
		return nil, fmt.Errorf("unexpected herdr call: %v", args)
	}
}

func (f *fakeHerdr) callsMatching(prefix ...string) [][]string {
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

func agentMap(name string, agent fakeAgent) map[string]any {
	return map[string]any{
		"name":         name,
		"agent":        agent.Kind,
		"agent_status": agent.Status,
		"cwd":          agent.Cwd,
		"pane_id":      agent.Pane,
	}
}

func jsonResult(result any) []byte {
	return jsonBytes(map[string]any{"result": result})
}

func jsonBytes(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func flagValue(args []string, name string) string {
	for i, arg := range args {
		if arg == name && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// fakeAdapter is a harness adapter with a fixed start command.
type fakeAdapter struct {
	name     string
	args     []string
	env      []string
	warning  string
	startErr error
	// sessions, when set, records the Session of every Start request.
	sessions *[]string
	// systems, when set, records the System of every Start request.
	systems *[]string
	// pins, when set, records the SessionPin of every Start request.
	pins *[]string
}

func (f fakeAdapter) Name() string { return f.name }

func (fakeAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{}, errors.New("the headless adapter must not run")
}

func (f fakeAdapter) Start(req harness.Request) (harness.Command, error) {
	if f.sessions != nil {
		*f.sessions = append(*f.sessions, req.Session)
	}
	if f.systems != nil {
		*f.systems = append(*f.systems, req.System)
	}
	if f.pins != nil {
		*f.pins = append(*f.pins, req.SessionPin)
	}
	return harness.Command{Bin: f.name, Args: f.args, Env: f.env, Warning: f.warning}, f.startErr
}

// noStartAdapter is an adapter without the interactive start command.
type noStartAdapter struct{}

func (noStartAdapter) Name() string { return "generic" }

func (noStartAdapter) Run(context.Context, harness.Request) (harness.Result, error) {
	return harness.Result{}, nil
}

func newTestRunner(t *testing.T, fake *fakeHerdr, mutate func(*Options)) *Runner {
	t.Helper()
	opts := Options{
		Worktree:   t.TempDir(),
		RunID:      "run-1",
		ParentPane: "w1:p1",
		Split:      "right",
		Environ:    []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
		Command:    fake.command,
		Stderr:     &strings.Builder{},
	}
	if mutate != nil {
		mutate(&opts)
	}
	runner, err := New(opts)
	require.NoError(t, err)
	return runner
}

func TestNewRequiresHerdr(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	base := Options{
		Worktree: t.TempDir(),
		RunID:    "run-1",
		Environ:  []string{"HERDR_ENV=1", "HERDR_PANE_ID=w1:p1"},
		Command:  fake.command,
	}

	_, err := New(Options{
		Worktree: base.Worktree,
		RunID:    base.RunID,
		Environ:  []string{},
		Command:  fake.command,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HERDR_ENV")

	_, err = New(Options{
		Worktree: base.Worktree,
		RunID:    base.RunID,
		Environ:  []string{"HERDR_ENV=1"},
		Command:  fake.command,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "HERDR_PANE_ID")

	_, err = New(Options{Worktree: base.Worktree, RunID: "", Environ: base.Environ, Command: fake.command})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "run id")

	_, err = New(Options{Worktree: "", RunID: base.RunID, Environ: base.Environ, Command: fake.command})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "worktree")

	failing := newFakeHerdr()
	failing.failList = true
	_, err = New(Options{
		Worktree: base.Worktree,
		RunID:    base.RunID,
		Environ:  base.Environ,
		Command:  failing.command,
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not usable")
}

func TestWrapRejectsHarnessWithoutStarter(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	_, err := runner.Wrap(noStartAdapter{}, "worker")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cannot run in a Herdr pane")
}

func TestTurnStartsPaneAndPrompts(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.readText = "worker output"
	var stderr strings.Builder
	runner := newTestRunner(t, fake, func(opts *Options) { opts.Stderr = &stderr })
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
	assert.Equal(t, agentName("", "worker", 0), result.Agent)

	split := fake.callsMatching("pane", "split")
	require.Len(t, split, 1)
	assert.Equal(t, "w1:p1", flagValue(split[0], "--pane"))
	assert.Equal(t, "right", flagValue(split[0], "--direction"))
	assert.Equal(t, runner.worktree, flagValue(split[0], "--cwd"))
	assert.Contains(t, split[0], "--no-focus")

	start := fake.callsMatching("agent", "start")
	require.Len(t, start, 1)
	assert.Equal(t, agentName("", "worker", 0), start[0][2])
	assert.Equal(t, "claude", flagValue(start[0], "--kind"))
	assert.Equal(t, "w1:p11", flagValue(start[0], "--pane"))
	assert.Equal(t, []string{
		"agent", "start", agentName("", "worker", 0), "--kind", "claude", "--pane", "w1:p11",
		"--", "--model", "top",
	}, start[0])

	prompt := fake.callsMatching("agent", "prompt")
	require.Len(t, prompt, 1)
	assert.Equal(t, "apply the change", prompt[0][3])
	assert.Contains(t, prompt[0], "--wait")

	assert.Contains(t, log.String(), "worker output")
	assert.Empty(t, stderr.String())
}

func TestTurnWarnsWhenStartDropsASetting(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	var stderr strings.Builder
	runner := newTestRunner(t, fake, func(opts *Options) { opts.Stderr = &stderr })
	adapter, err := runner.Wrap(fakeAdapter{
		name:    "opencode",
		warning: "opencode's interactive command cannot select a model",
	}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Model: "mid", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)
	assert.Contains(t, stderr.String(), "warning: worker: opencode's interactive command cannot select a model")
}

func TestTurnRoutesWarningToCallbackInsteadOfStderr(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	var stderr strings.Builder
	var warnings []string
	runner := newTestRunner(t, fake, func(opts *Options) {
		opts.Stderr = &stderr
		opts.Warn = func(msg string) { warnings = append(warnings, msg) }
	})
	adapter, err := runner.Wrap(fakeAdapter{
		name:    "opencode",
		warning: "opencode interactive ignores model selection",
	}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Model: "mid", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)
	assert.Empty(t, stderr.String())
	require.Len(t, warnings, 1)
	assert.Equal(t, "worker: opencode interactive ignores model selection", warnings[0])
}

func TestTurnReusesLiveAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusIdle, Cwd: runner.worktree, Pane: "w1:p9"}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "again", Session: "worker-tok",
	})
	require.NoError(t, err)
	assert.Empty(t, fake.callsMatching("pane", "split"))
	assert.Empty(t, fake.callsMatching("agent", "start"))
	require.Len(t, fake.callsMatching("agent", "prompt"), 1)
}

func TestSessionTokenReusesAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{Dir: runner.worktree, Prompt: "one"})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)

	second, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Session: first.Session,
	})
	require.NoError(t, err)
	assert.Equal(t, first.Session, second.Session)
	assert.Len(t, fake.callsMatching("agent", "start"), 1, "the conversation is reused")
	assert.Empty(t, fake.callsMatching("pane", "close"))
	assert.Len(t, fake.callsMatching("agent", "prompt"), 2)
}

func TestNewSessionRotatesAgent(t *testing.T) {
	t.Parallel()
	for name, session := range map[string]string{"empty": "", "foreign": "gv-w-other"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fake := newFakeHerdr()
			runner := newTestRunner(t, fake, nil)
			adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
			require.NoError(t, err)

			first, err := adapter.Run(context.Background(), harness.Request{Dir: runner.worktree, Prompt: "one"})
			require.NoError(t, err)

			second, err := adapter.Run(context.Background(), harness.Request{
				Dir: runner.worktree, Prompt: "two", Session: session,
			})
			require.NoError(t, err)
			assert.NotEmpty(t, second.Session)
			assert.NotEqual(t, first.Session, second.Session, "a fresh agent gets a fresh token")
			closed := fake.callsMatching("pane", "close")
			require.Len(t, closed, 1)
			assert.Equal(t, "w1:p11", closed[0][2])
			assert.Len(t, fake.callsMatching("agent", "start"), 2)
		})
	}
}

func TestStarterNeverGetsSession(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	var sessions []string
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", sessions: &sessions}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "stale-harness-id",
	})
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{Dir: runner.worktree, Prompt: "go"})
	require.NoError(t, err)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: result.Session,
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"", ""}, sessions, "a token is never a harness session ID")
}

// TestLegacyHostIgnoresTurnFiles pins that the multiplexer keeps its prompt:
// it does not implement turnFileHost, so no done section is appended and no
// file is touched.
func TestLegacyHostIgnoresTurnFiles(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)
	done := filepath.Join(t.TempDir(), "turn.done")
	require.NoError(t, os.WriteFile(done, []byte("keep\n"), 0o600))

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "go",
		Turn:   harness.TurnFiles{Done: done},
	})
	require.NoError(t, err)

	prompt := fake.callsMatching("agent", "prompt")
	require.Len(t, prompt, 1)
	text := prompt[0][3]
	assert.Equal(t, "go", text, "the multiplexer prompt is unchanged")
	body, err := os.ReadFile(done) //nolint:gosec // test temp file
	require.NoError(t, err)
	assert.Equal(t, "keep\n", string(body), "the multiplexer does not clear a done file")
}

func TestStopMissingAgentIsNotAnError(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	require.NoError(t, runner.host.stop(context.Background(), "gv-w-missing"))
	assert.Empty(t, fake.callsMatching("pane", "close"))
}

func TestTurnBlocked(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.promptStatus = statusBlocked
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "reviewer-1")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "review",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.True(t, result.Prompted)
	assert.Equal(t, agentName("", "reviewer-1", 0), result.Agent)
	assert.NotEmpty(t, result.Session, "a blocked turn carries the session a resume settles it in")
}

func TestBlockedAgentBeforePromptIsUnpromptedBlock(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusBlocked, Cwd: runner.worktree, Pane: "w1:p9"}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "worker-tok",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the prompt never reached the agent")
	assert.Empty(t, fake.callsMatching("agent", "prompt"), "a blocked agent is not prompted")
	assert.Empty(t, fake.callsMatching("agent", "wait"), "a blocked agent is not settled")

	// Answering the dialog leaves the agent idle; the next turn sends the
	// prompt instead of blocking again.
	fake.mu.Lock()
	agent := fake.agents[name]
	agent.Status = statusIdle
	fake.agents[name] = agent
	fake.mu.Unlock()

	result, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "worker-tok",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Len(t, fake.callsMatching("agent", "prompt"), 1)
}

func TestResumePendingWaitsAndSkipsPrompt(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.waitStatuses = []string{statusIdle}
	fake.readText = "finished output"
	runner := newTestRunner(t, fake, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusWorking, Cwd: runner.worktree, Pane: "w1:p9"}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	var log strings.Builder
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	result, err := adapter.Run(ctx, harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true, Stdout: &log,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	assert.Empty(t, fake.callsMatching("agent", "prompt"))
	wait := fake.callsMatching("agent", "wait")
	require.Len(t, wait, 1)
	assert.Equal(t, []string{
		"agent", "wait", name, "--until", "idle", "--until", "done",
		"--timeout",
	}, wait[0][:8])
	assert.NotEmpty(t, wait[0][8])
	assert.Contains(t, log.String(), "finished output")
	assert.Empty(t, fake.callsMatching("pane", "close"), "a pending turn is never killed")
	assert.NotEmpty(t, result.Session, "the settled turn records a session")
}

func TestResumePendingStillBlocked(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusBlocked, Cwd: runner.worktree, Pane: "w1:p9"}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.True(t, result.Prompted, "the prior turn was already submitted")
	assert.Empty(t, fake.callsMatching("agent", "prompt"))
	assert.Empty(t, fake.callsMatching("agent", "wait"))
}

func TestResumePendingMissingAgentPrompts(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.readText = "new output"
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", args: []string{"--model", "top"}}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go again", ResumePending: true,
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	require.Len(t, fake.callsMatching("pane", "split"), 1)
	require.Len(t, fake.callsMatching("agent", "start"), 1)
	require.Len(t, fake.callsMatching("agent", "prompt"), 1)
}

func TestTurnRejectsUnknownState(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.promptStatus = statusUnknown
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown")
}

func TestStartupBlockIsNotPrompted(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.startErr = &callError{Code: "agent_not_ready", Message: "blocked during startup"}
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the prompt never reached the agent")
	assert.Empty(t, fake.callsMatching("agent", "prompt"))
	assert.Empty(t, fake.callsMatching("pane", "close"), "the pane keeps the startup dialog")
	assert.Contains(t, fake.panes, "w1:p11")
}

func TestStartFailureClosesPane(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	fake.startErr = errors.New("agent did not start")
	runner := newTestRunner(t, fake, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "agent did not start")
	closed := fake.callsMatching("pane", "close")
	require.Len(t, closed, 1)
	assert.Equal(t, "w1:p11", closed[0][2])
}

func TestTurnRejectsForeignAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHerdr()
	runner := newTestRunner(t, fake, nil)
	name := agentName("", "worker", 0)
	fake.agents[name] = fakeAgent{Kind: "opencode", Status: statusIdle, Cwd: runner.worktree, Pane: "w1:p9"}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "runs opencode, not claude")

	fake.agents[name] = fakeAgent{Kind: "claude", Status: statusIdle, Cwd: t.TempDir(), Pane: "w1:p9"}
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "works in")
}

func TestAgentNames(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		change    string
		role      string
		reviewers int
		want      string
	}{
		"worker with phase":    {change: "change", role: "worker-p1", reviewers: 1, want: "change-worker-phase1"},
		"worker without phase": {change: "change", role: "worker", reviewers: 1, want: "change-worker"},
		"single reviewer":      {change: "change", role: "reviewer-1-p2", reviewers: 1, want: "change-reviewer-phase2"},
		"first of two reviewers": {
			change: "change", role: "reviewer-1-p2", reviewers: 2, want: "change-reviewer-1-phase2",
		},
		"second of two reviewers": {
			change: "change", role: "reviewer-2-p2", reviewers: 2, want: "change-reviewer-2-phase2",
		},
		"final worker":   {change: "change", role: "final-worker", reviewers: 1, want: "change-final-worker"},
		"final reviewer": {change: "change", role: "final-reviewer", reviewers: 1, want: "change-final-reviewer"},
		"single final reviewer": {
			change: "change", role: "final-reviewer-1", reviewers: 1, want: "change-final-reviewer",
		},
		"numbered final reviewer": {
			change: "change", role: "final-reviewer-2", reviewers: 2, want: "change-final-reviewer-2",
		},
		"empty change": {change: "", role: "worker-p1", reviewers: 0, want: "gv-worker-phase1"},
		"long change truncates with hash": {
			change: "tui-implement-view", role: "reviewer-1-p1", reviewers: 1,
			want: "tui-impleme-4697-reviewer-phase1",
		},
		"change at the limit stays whole": {
			change: "tui-implement-view", role: "worker-p1", reviewers: 1,
			want: "tui-implement-view-worker-phase1",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tc.want, agentName(tc.change, tc.role, tc.reviewers))
		})
	}
}

func TestAgentNameStaysWithinHerdrLimit(t *testing.T) {
	t.Parallel()
	slugs := []string{
		"tui-implement-view",
		"tui-implement-viewer", // shares the truncated prefix
		"a-very-long-change-slug-for-truncation",
	}
	seen := map[string]string{}
	for _, slug := range slugs {
		for _, role := range []string{"worker-p1", "reviewer-1-p12", "final-reviewer-2"} {
			name := agentName(slug, role, 2)
			assert.LessOrEqual(t, len(name), agentNameLimit, name)
			assert.NotContains(t, name, "--")
			if other, ok := seen[name]; ok {
				t.Fatalf("name %q shared by %q and %q", name, other, slug+","+role)
			}
			seen[name] = slug + "," + role
		}
	}
}

func TestAgentNameIncludesLanePhase(t *testing.T) {
	t.Parallel()
	worker3 := agentName("change", "worker-p3", 1)
	worker4 := agentName("change", "worker-p4", 1)
	assert.NotEqual(t, worker3, worker4, "lanes with the same lineup get separate panes")
	assert.Equal(t, "change-worker-phase3", worker3)
	assert.Equal(t, "change-reviewer-phase4", agentName("change", "reviewer-1-p4", 1))
	assert.Equal(t, "change-reviewer-1-phase4", agentName("change", "reviewer-1-p4", 2))
}

func TestRoleBaseTeam(t *testing.T) {
	t.Parallel()
	cases := map[string][2]string{
		"worker":         {"worker", ""},
		"reviewer-1":     {"reviewer-1", ""},
		"worker-p3":      {"worker", "p3"},
		"reviewer-2-p12": {"reviewer-2", "p12"},
		"worker-px":      {"worker-px", ""},
		"worker-p":       {"worker-p", ""},
	}
	for role, want := range cases {
		base, team := roleBaseTeam(role)
		assert.Equal(t, want[0], base, role)
		assert.Equal(t, want[1], team, role)
	}
}

func TestCallReadsErrorEnvelopeFromStderr(t *testing.T) {
	t.Parallel()
	calls := 0
	c := &client{command: func(context.Context, ...string) ([]byte, []byte, error) {
		calls++
		if calls == 1 {
			return nil,
				[]byte(`{"error":{"code":"agent_not_found","message":"agent target x not found"}}`),
				errors.New("exit status 1")
		}
		return nil,
			[]byte(`{"error":{"code":"server_down","message":"herdr server stopped"}}`),
			errors.New("exit status 1")
	}}

	_, ok, err := c.getAgent(context.Background(), "x")
	require.NoError(t, err)
	assert.False(t, ok, "a missing agent is not an error")

	_, _, err = c.getAgent(context.Background(), "y")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "server_down")
	assert.Contains(t, err.Error(), "herdr server stopped")
}
