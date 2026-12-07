package runner

import (
	"context"
	"errors"
	"fmt"
	"maps"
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

// fakeHC answers the herdr-core commands the runner uses.
type fakeHC struct {
	mu          sync.Mutex
	calls       [][]string
	terminal    string
	terminals   map[string]fakeHCTerminal
	startStatus string
	// blockedGets makes a blocked start clear itself: the first N `hc get`
	// calls on it report blocked, then it goes idle, like a program that is
	// still logging in.
	blockedGets int
	sendStatus  string
	sendWait    *waitResult
	waitResults []waitResult
	readText    string
	runErr      error
	sendErr     *coreError
	readErr     error
	killDelay   int
	killPolls   map[string]int
	// getScript sets an agent's status on each `hc get` after its prompt, one
	// entry per call, so a test can make an agent wake up after its turn ends.
	getScript map[string][]fakeHCTerminal
	sent      map[string]bool
	// runGate blocks `hc run` for one name until the channel closes, which
	// lets a test hold a warm spare in its starting state.
	runGate  map[string]chan struct{}
	runCount map[string]int
	// onSend runs after hc accepts a send, so a test can act like the agent.
	onSend func(name string)
}

// fakeHCTerminal is one child terminal's state.
type fakeHCTerminal struct {
	address string
	kind    string
	status  string
	cwd     string
	state   string
	pid     int
	turn    int
	labels  map[string]string
}

func newFakeHC() *fakeHC {
	return &fakeHC{
		terminal:  "t16",
		terminals: map[string]fakeHCTerminal{},
		killPolls: map[string]int{},
		getScript: map[string][]fakeHCTerminal{},
		sent:      map[string]bool{},
		runGate:   map[string]chan struct{}{},
		runCount:  map[string]int{},
	}
}

// notFoundHC is hc's error body for a missing terminal.
func notFoundHC(name string) []byte {
	return jsonBytes(map[string]any{
		"error": map[string]any{"kind": "not_found", "message": "no terminal \"" + name + "\""},
	})
}

func (f *fakeHC) addAgent(name, kind, status, cwd string) {
	f.addAgentWithLabels(name, kind, status, cwd, nil)
}

// addAgentWithLabels adds a live terminal carrying labels.
func (f *fakeHC) addAgentWithLabels(
	name, kind, status, cwd string,
	labels map[string]string,
) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.terminals[name] = fakeHCTerminal{
		kind:   kind,
		status: status,
		cwd:    cwd,
		state:  "live",
		labels: labels,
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

func (f *fakeHC) command(ctx context.Context, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, append([]string(nil), args...))
	if args[0] == "run" {
		if gate := f.runGate[flagValue(args, "--name")]; gate != nil {
			f.mu.Unlock()
			select {
			case <-gate:
			case <-ctx.Done():
				f.mu.Lock()
				return nil, nil, ctx.Err()
			}
			f.mu.Lock()
		}
	}
	defer f.mu.Unlock()

	switch args[0] {
	case "ls":
		return f.listTerminals(args), nil, nil
	case "label":
		return f.setLabels(args)
	case "get":
		return f.getTerminal(args)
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
		labels := map[string]string{}
		for i, arg := range args {
			if arg != "--label" || i+1 >= len(args) {
				continue
			}
			label, value, ok := strings.Cut(args[i+1], "=")
			if ok {
				labels[label] = value
			}
		}
		f.runCount[name]++
		addr := "t-" + name
		if f.runCount[name] > 1 {
			addr = fmt.Sprintf("t-%s-%d", name, f.runCount[name])
		}
		terminal := fakeHCTerminal{
			address: addr,
			kind:    labelValue(args, "gv.harness"),
			status:  status,
			cwd:     flagValue(args, "--cwd"),
			state:   "live",
			pid:     100,
			turn:    1,
			labels:  labels,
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
		f.sent[name] = true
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
		if f.onSend != nil {
			f.onSend(name)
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
	case "kill":
		name := args[1]
		terminal, ok := f.terminals[name]
		if !ok {
			return nil, notFoundHC(name), errors.New("exit status 3")
		}
		f.killPolls[name] = f.killDelay
		terminal.status = ""
		f.terminals[name] = terminal
		return jsonBytes(map[string]any{"ok": true}), nil, nil
	case "rm":
		name := args[1]
		terminal, ok := f.terminals[name]
		if !ok {
			return nil, notFoundHC(name), errors.New("exit status 3")
		}
		if terminal.state == "live" {
			return nil, jsonBytes(map[string]any{
				"error": map[string]any{"kind": "invalid", "message": name + " is still running"},
			}), errors.New("exit status 2")
		}
		delete(f.terminals, name)
		return jsonBytes(map[string]any{"ok": true}), nil, nil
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

// getTerminal answers one `hc get`. The caller holds the lock.
func (f *fakeHC) getTerminal(args []string) ([]byte, []byte, error) {
	name := args[1]
	if script := f.getScript[name]; len(script) > 0 && f.sent[name] {
		next := f.terminals[name]
		next.status = script[0].status
		if script[0].turn > 0 {
			next.turn = script[0].turn
		}
		f.terminals[name] = next
		f.getScript[name] = script[1:]
	}
	terminal, ok := f.terminals[name]
	if f.blockedGets > 0 && ok && terminal.status == statusBlocked && !f.sent[name] {
		f.blockedGets--
		if f.blockedGets == 0 {
			cleared := terminal
			cleared.status = statusIdle
			f.terminals[name] = cleared
		}
	}
	if polls, killed := f.killPolls[name]; ok && killed {
		// A killed program takes killDelay polls to exit.
		if polls <= 0 {
			terminal.state = "finished"
			f.terminals[name] = terminal
			delete(f.killPolls, name)
		} else {
			f.killPolls[name] = polls - 1
		}
	}
	if !ok {
		return nil, notFoundHC(name), errors.New("exit status 3")
	}
	return f.terminalJSON(name, terminal), nil, nil
}

// listTerminals answers `hc ls` with the terminals that carry every requested
// label. The caller holds the lock.
func (f *fakeHC) listTerminals(args []string) []byte {
	want := map[string]string{}
	for i, arg := range args {
		if arg != "--label" || i+1 >= len(args) {
			continue
		}
		name, value, ok := strings.Cut(args[i+1], "=")
		if ok {
			want[name] = value
		}
	}
	terminals := []any{}
	for name, terminal := range f.terminals {
		if terminal.state != "live" || !labelsMatch(terminal.labels, want) {
			continue
		}
		entry := map[string]any{
			"address": "t-" + name,
			"name":    name,
			"state":   terminal.state,
		}
		if terminal.status != "" {
			entry["status"] = terminal.status
		}
		terminals = append(terminals, entry)
	}
	return jsonBytes(map[string]any{"terminals": terminals})
}

// setLabels answers `hc label`. The caller holds the lock.
func (f *fakeHC) setLabels(args []string) ([]byte, []byte, error) {
	name := args[1]
	terminal, ok := f.terminals[name]
	if !ok {
		return nil, notFoundHC(name), errors.New("exit status 3")
	}
	if terminal.labels == nil {
		terminal.labels = map[string]string{}
	}
	for _, pair := range args[2:] {
		label, value, ok := strings.Cut(pair, "=")
		if !ok {
			continue
		}
		if value == "" {
			delete(terminal.labels, label)
			continue
		}
		terminal.labels[label] = value
	}
	f.terminals[name] = terminal
	return jsonBytes(map[string]any{"ok": true}), nil, nil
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
	// A turn that ended leaves the terminal in that state, as in hc.
	if terminal, ok := f.terminals[name]; ok && wait.Ended && wait.Status != "" {
		terminal.status = wait.Status
		f.terminals[name] = terminal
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
	maps.Copy(labels, terminal.labels)
	if terminal.kind != "" {
		labels["gv.harness"] = terminal.kind
	}
	addr := terminal.address
	if addr == "" {
		addr = "t-" + name
	}
	body := map[string]any{
		"address": addr,
		"name":    name,
		"cwd":     terminal.cwd,
		"state":   state,
		"labels":  labels,
	}
	if terminal.status != "" {
		body["status"] = map[string]any{"state": terminal.status}
	}
	if terminal.pid > 0 {
		body["pid"] = terminal.pid
	}
	if terminal.turn > 0 {
		body["turn"] = terminal.turn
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

// labelsMatch reports whether a terminal carries every wanted label.
func labelsMatch(labels, want map[string]string) bool {
	for key, value := range want {
		if labels[key] != value {
			return false
		}
	}
	return true
}

// newCoreRunner builds a runner that talks to the fake hc. The turn-end loop
// polls every millisecond.
func newCoreRunner(t *testing.T, fake *fakeHC) *Runner {
	t.Helper()
	return newCoreRunnerBuilder(t, fake, SettleOptions{
		Poll: time.Millisecond,
	}, ReadyOptions{StartQuiet: -1, DeliveryCheck: -1}, nil)
}

// newCoreRunnerInGrid is newCoreRunner with a shared slot grid.
func newCoreRunnerInGrid(t *testing.T, fake *fakeHC, grid *Grid) *Runner {
	t.Helper()
	return newCoreRunnerBuilder(t, fake, SettleOptions{
		Poll: time.Millisecond,
	}, ReadyOptions{StartQuiet: -1, DeliveryCheck: -1}, grid)
}

// newCoreRunnerBuilder builds the runner every core test uses.
func newCoreRunnerBuilder(
	t *testing.T,
	fake *fakeHC,
	settle SettleOptions,
	ready ReadyOptions,
	grid *Grid,
) *Runner {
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
		Grid:        grid,
		Reviewers:   2,
		Environ:     []string{"HC_TERMINAL_ID=" + fake.terminal},
		CoreCommand: fake.command,
		Settle:      settle,
		Ready:       ready,
		Stderr:      &strings.Builder{},
	})
	require.NoError(t, err)
	return runner
}

// TestCoreStartPassesFinalEffortAndRestartsOnChange pins that a hosted final
// reviewer starts with the request's effort, and a later turn at a different
// effort replaces the agent instead of reusing its conversation.
func TestCoreStartPassesFinalEffortAndRestartsOnChange(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	inner, err := harness.Lookup("claude", harness.Options{})
	require.NoError(t, err)
	adapter, err := runner.Wrap(inner, "final-reviewer-1")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "review", Effort: "high",
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, "high", flagValue(run[0], "--effort"))

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "review again", Session: first.Session, Effort: "max",
	})
	require.NoError(t, err)
	run = fake.callsMatching("run")
	require.Len(t, run, 2, "a changed effort restarts the agent")
	assert.Equal(t, "max", flagValue(run[1], "--effort"))
}

// TestRoleAdapterResumesOnlyItsLiveAgent pins the hosted probe rule: a saved
// token continues only while the role's agent is live and holds it.
func TestRoleAdapterResumesOnlyItsLiveAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "final-reviewer-1")
	require.NoError(t, err)
	probe, ok := adapter.(harness.SessionProbe)
	require.True(t, ok, "a hosted role adapter reports whether a session resumes")

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "round 1",
		Stdout: &strings.Builder{},
		Role:   "reviewer-1",
		Step:   harness.Step{Kind: "final-review", Output: "verdict.md"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	assert.True(t, probe.Resumes(first.Session))
	assert.False(t, probe.Resumes("another-session"))

	fake.finish(first.Agent)
	assert.False(t, probe.Resumes(first.Session), "a lost agent cannot continue its conversation")

	second, err := adapter.Run(context.Background(), harness.Request{
		Dir:     runner.worktree,
		Prompt:  "round 2",
		Stdout:  &strings.Builder{},
		Role:    "reviewer-1",
		Session: first.Session,
		Step:    harness.Step{Kind: "final-review", Output: "verdict.md"},
	})
	require.NoError(t, err)
	require.NotEmpty(t, second.Session)
	assert.NotEqual(t, first.Session, second.Session, "a fresh agent gets a new token")
	assert.True(t, probe.Resumes(second.Session))
}

// TestRoleAdapterRestartsOnNewSystem pins that a live agent whose system text
// differs cannot carry the turn: the runner stops it and starts a fresh agent
// with the new system text.
func TestRoleAdapterRestartsOnNewSystem(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	var systems []string
	adapter, err := runner.Wrap(fakeAdapter{name: "claude", systems: &systems}, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "first",
		System: "system-one",
		Stdout: &strings.Builder{},
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	require.Len(t, systems, 1)
	assert.Equal(t, "system-one", systems[0])

	second, err := adapter.Run(context.Background(), harness.Request{
		Dir:     runner.worktree,
		Prompt:  "second",
		System:  "system-two",
		Session: first.Session,
		Stdout:  &strings.Builder{},
	})
	require.NoError(t, err)
	assert.NotEqual(t, first.Session, second.Session, "a system change starts a new conversation")
	assert.Len(t, systems, 2)
	assert.Equal(t, "system-two", systems[1])
	assert.Len(t, fake.callsMatching("run"), 2, "the old agent is stopped and a new one starts")
}

// TestRoleAdapterPrependsSystemOnFreshPrompt pins the hosted fallback for a
// harness with no system-prompt flag: only a fresh agent's first prompt carries
// the system text.
func TestRoleAdapterPrependsSystemOnFreshPrompt(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "opencode"}, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "first",
		System: "system-one",
		Stdout: &strings.Builder{},
	})
	require.NoError(t, err)
	sends := fake.callsMatching("send")
	require.Len(t, sends, 1)
	assert.Equal(t, "system-one\n\nfirst", sends[0][len(sends[0])-1])

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir:     runner.worktree,
		Prompt:  "second",
		System:  "system-one",
		Session: first.Session,
		Stdout:  &strings.Builder{},
	})
	require.NoError(t, err)
	sends = fake.callsMatching("send")
	require.Len(t, sends, 2)
	assert.Equal(t, "second", sends[1][len(sends[1])-1], "a resumed agent keeps the system text it has")
	assert.Len(t, fake.callsMatching("run"), 1, "the same system text keeps one agent")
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
	assert.Equal(t, agentName("rate-limit-api", "worker", 2), result.Agent)

	name := agentName("rate-limit-api", "worker", 2)
	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, []string{
		"run", "--bg", "--no-notify", "--json",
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

func TestCoreTurnPrefixesEnv(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{
		name: "opencode",
		args: []string{"--standalone"},
		env:  []string{"OPENCODE_CONFIG_CONTENT={}", "SECOND=2"},
	}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, []string{
		"run", "--bg", "--no-notify", "--json",
		"--name", agentName("rate-limit-api", "worker", 2),
		"--cwd", runner.worktree,
		"--label", "gv.run=run-1",
		"--label", "gv.harness=opencode",
		"--label", "gv.role=worker",
		"--label", "gv.change=rate-limit-api",
		"--", "env", "OPENCODE_CONFIG_CONTENT={}", "SECOND=2", "opencode", "--standalone",
	}, run[0], "a command with env runs through env")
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
	assert.Equal(t, agentName("rate-limit-api", "worker-p3", 2), flagValue(run[0], "--name"))
	assert.Equal(t, "worker", labelValue(run[0], "gv.role"))
	assert.Equal(t, "p3", labelValue(run[0], "gv.team"))
	assert.Equal(t, "rate-limit-api", labelValue(run[0], "gv.change"))
}

func TestCoreLaneReviewerLabelsBaseRole(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "reviewer-1-p4")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, "rate-limit-api-reviewer-1-phase4", flagValue(run[0], "--name"))
	assert.Equal(t, "reviewer-1", labelValue(run[0], "gv.role"))
	assert.Equal(t, "p4", labelValue(run[0], "gv.team"))
}

// TestCoreLaneAgentsShowInGrid checks every lane's agent starts without
// herdr.* labels and opens a pane in the shared grid.
func TestCoreLaneAgentsShowInGrid(t *testing.T) {
	t.Parallel()
	fakeApp := &wallFakeApp{}
	wall := Wall{
		Space:   "sp-1",
		Tab:     "tb-1",
		RunTab:  true,
		RunPane: "p0",
	}
	fakeHC := &wallFakeHC{}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	cases := []struct {
		role string
		name string
		pane string
	}{
		{role: "worker-p3", name: "rate-limit-api-worker-phase3", pane: "p1"},
		{role: "reviewer-1-p4", name: "rate-limit-api-reviewer-1-phase4", pane: "p2"},
		{role: "final-reviewer-1", name: "rate-limit-api-final-reviewer-1", pane: "p3"},
	}
	for _, tc := range cases {
		fake := newFakeHC()
		runner := newCoreRunnerInGrid(t, fake, grid)
		adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, tc.role)
		require.NoError(t, err)

		_, err = adapter.Run(context.Background(), harness.Request{
			Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
		})
		require.NoError(t, err)

		run := fake.callsMatching("run")
		require.Len(t, run, 1)
		assert.Equal(t, tc.name, flagValue(run[0], "--name"))
		assert.Empty(t, labelValue(run[0], "herdr.space"))
		assert.Empty(t, labelValue(run[0], "herdr.tab"))
	}

	shows := fakeApp.showRequests()
	require.Len(t, shows, len(cases)*2)
	for i, tc := range cases {
		open := shows[i*2]
		assert.Equal(t, "t-"+tc.name, open.Terminal)
		assert.Equal(t, tc.pane, open.Pane)
		detach := shows[i*2+1]
		assert.Empty(t, detach.Terminal, "a clean turn closes its pane")
		assert.Equal(t, tc.pane, detach.Pane)
	}
}

// TestCoreReplacementShowsAfterCleanTurn checks the agent that replaces a
// stopped one starts without herdr.* labels, in a fresh pane because the clean
// previous turn closed its own.
func TestCoreReplacementShowsAfterCleanTurn(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 2
	fakeApp := &wallFakeApp{}
	fakeHC := &wallFakeHC{}
	wall := Wall{
		Space:   "sp-1",
		Tab:     "tb-1",
		RunTab:  true,
		RunPane: "p0",
	}
	grid := NewGrid(wall, WallOptions{
		RunID:       "run-1",
		CoreCommand: fakeHC.command,
		AppCommand:  fakeApp.command,
	}, nil)
	runner := newCoreRunnerInGrid(t, fake, grid)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one",
	})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)
	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two",
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 2, "a new session replaces the agent")
	for i, call := range run {
		assert.Empty(t, labelValue(call, "herdr.space"), "start %d", i)
		assert.Empty(t, labelValue(call, "herdr.tab"), "start %d", i)
	}
	shows := fakeApp.showRequests()
	require.Len(t, shows, 4)
	assert.Equal(t, "p1", shows[0].Pane)
	assert.Empty(t, shows[1].Terminal, "the clean first turn closed its pane")
	assert.Equal(t, "p2", shows[2].Pane, "the replacement opens a fresh pane")
	assert.Empty(t, shows[3].Terminal)
	assert.Equal(t, [][]string{{
		"kill", agentName("rate-limit-api", "worker", 2), "--json",
	}}, fake.callsMatching("kill"))
}

func TestCoreResumeSettlesLiveAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.readText = "finished output"
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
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

func TestCoreNewSessionStopsAndRestarts(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.killDelay = 2
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{Dir: runner.worktree, Prompt: "one"})
	require.NoError(t, err)
	require.NotEmpty(t, first.Session)

	again, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Session: first.Session,
	})
	require.NoError(t, err)
	assert.Equal(t, first.Session, again.Session)
	assert.Empty(t, fake.callsMatching("kill"), "the matching token reuses the agent")

	fresh, err := adapter.Run(context.Background(), harness.Request{Dir: runner.worktree, Prompt: "three"})
	require.NoError(t, err)
	assert.NotEqual(t, first.Session, fresh.Session)

	name := agentName("rate-limit-api", "worker", 2)
	assert.Equal(t, [][]string{{"kill", name, "--json"}}, fake.callsMatching("kill"))
	// The fake refuses rm on a live terminal, so one rm call proves stop
	// waited for the kill to land.
	assert.Equal(t, [][]string{{"rm", name, "--json"}}, fake.callsMatching("rm"))
	assert.Len(t, fake.callsMatching("run"), 2)
	assert.Len(t, fake.callsMatching("send"), 3)
}

func TestCoreResumePendingWithoutSessionKeepsAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusIdle, runner.worktree)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", ResumePending: true,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, result.Session)
	assert.Empty(t, fake.callsMatching("kill"), "a pending turn settles in its live terminal")
	assert.Empty(t, fake.callsMatching("run"))
}

func TestCoreStopMissingAgentIsNotAnError(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	require.NoError(t, runner.host.stop(context.Background(), "gv-w-missing"))
	assert.Empty(t, fake.callsMatching("rm"))
}

func TestCoreRejectsWrongHarness(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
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

func TestCoreStartupBlockThatClearsIsPrompted(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.startStatus = statusBlocked
	fake.blockedGets = 3
	fake.readText = "agy ready"
	runner := newCoreRunnerBuilder(t, fake, SettleOptions{
		Poll: time.Millisecond,
	}, ReadyOptions{
		StartQuiet:    time.Millisecond,
		Poll:          time.Millisecond,
		BlockedGrace:  5 * time.Second,
		DeliveryCheck: -1,
	}, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "agy"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked, "a status that clears on its own is not a dialog")
	assert.NotEmpty(t, fake.callsMatching("send"))
}

func TestCoreStartupBlockThatHoldsStillBlocks(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.startStatus = statusBlocked
	fake.readText = "trust this folder?"
	runner := newCoreRunnerBuilder(t, fake, SettleOptions{}, ReadyOptions{
		StartQuiet:    time.Millisecond,
		Poll:          time.Millisecond,
		BlockedGrace:  30 * time.Millisecond,
		DeliveryCheck: -1,
	}, nil)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted)
	assert.Empty(t, fake.callsMatching("send"))
}

func TestCoreBlockedDuringSettle(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusWorking, runner.worktree)
	fake.waitResults = []waitResult{{
		Ended:  true,
		Reason: "status",
		Status: statusBlocked,
	}}
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "worker-tok",
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked, "a blocked earlier turn is an unprompted block")
	assert.False(t, result.Prompted, "the prompt was never sent")
	assert.Empty(t, fake.callsMatching("send"), "a blocked settle stops before the prompt")
}

func TestCoreResumePendingBlockedDuringSettle(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	name := agentName("rate-limit-api", "worker", 2)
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
	name := agentName("rate-limit-api", "worker", 2)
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
	name := agentName("rate-limit-api", "worker", 2)
	fake.addAgent(name, "claude", statusBlocked, runner.worktree)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Session: "worker-tok",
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
		Dir: runner.worktree, Prompt: "go", Session: "worker-tok",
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
	assert.Equal(t, agentName("rate-limit-api", "worker", 2), result.Agent)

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

// A prompt lost at startup leaves the agent idle with the turn counter
// unmoved. The runner sends it again instead of waiting out the call.
func TestCoreResendsLostPrompt(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.sendWait = &waitResult{Ended: false, Reason: "timeout", Status: statusIdle}
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	_, err = adapter.Run(ctx, harness.Request{Dir: runner.worktree, Prompt: "go"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "never started the turn after two sends")
	assert.Len(t, fake.callsMatching("send"), 2, "one resend, then give up")
}

// TestCoreResendsLostNudge pins that a nudge goes through the lost-prompt path:
// an idle check-in with the turn counter unmoved resends the nudge once.
func TestCoreResendsLostNudge(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunnerBuilder(t, fake, SettleOptions{
		Poll:       time.Millisecond,
		NudgeAfter: time.Millisecond,
		MaxNudges:  3,
	}, ReadyOptions{StartQuiet: -1, DeliveryCheck: -1}, nil)
	done := filepath.Join(t.TempDir(), "turn.done")
	sent := 0
	fake.mu.Lock()
	fake.onSend = func(string) {
		sent++
		switch sent {
		case 1:
			// The prompt starts. The next send, the nudge, arrives as a lost
			// check-in.
			fake.sendWait = &waitResult{Ended: false, Reason: "timeout", Status: statusIdle}
		case 2:
			// The nudge's first send was lost; let the resend start it.
			fake.sendWait = nil
		case 3:
			// The resent nudge runs, and the agent finishes.
			require.NoError(t, os.WriteFile(done, []byte("finished\n"), 0o600))
		}
	}
	fake.mu.Unlock()
	adapter, _ := newWorker(t, runner)

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir:    runner.worktree,
		Prompt: "go",
		Turn: harness.TurnFiles{
			Done:  done,
			Block: filepath.Join(t.TempDir(), "turn.json"),
		},
	})
	require.NoError(t, err)
	assert.False(t, result.Blocked)
	sends := fake.callsMatching("send")
	require.Len(t, sends, 3, "the lost nudge is sent once more")
	assert.Contains(t, sends[1][len(sends[1])-1], done)
	assert.Contains(t, sends[2][len(sends[2])-1], done)
}

// TestCoreFailsAfterNudgeCap pins the turn-end failure: the nudge cap returns
// errNoDoneFile naming the role, agent, file, and count.
func TestCoreFailsAfterNudgeCap(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunnerBuilder(t, fake, SettleOptions{
		Poll:       time.Millisecond,
		NudgeAfter: time.Millisecond,
		MaxNudges:  2,
	}, ReadyOptions{StartQuiet: -1, DeliveryCheck: -1}, nil)
	done := filepath.Join(t.TempDir(), "turn.done")
	adapter, name := newWorker(t, runner)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err := adapter.Run(ctx, harness.Request{
		Dir:    runner.worktree,
		Prompt: "go",
		Turn: harness.TurnFiles{
			Done:  done,
			Block: filepath.Join(t.TempDir(), "turn.json"),
		},
	})
	require.ErrorIs(t, err, errNoDoneFile)
	message := err.Error()
	assert.Contains(t, message, "worker", "the role names the failed turn")
	assert.Contains(t, message, name)
	assert.Contains(t, message, done)
	assert.Contains(t, message, "2 nudges")
	assert.Len(t, fake.callsMatching("send"), 3, "the prompt and two nudges, then the failure")
}

func TestCheckinTimeoutCapsDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	defer cancel()
	assert.Equal(t, "30", checkinTimeout(ctx, 30*time.Second))
	assert.Equal(t, "30", checkinTimeout(context.Background(), 30*time.Second))
	assert.Empty(t, checkinTimeout(context.Background(), -1))
	short, cancelShort := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShort()
	assert.Equal(t, "5", checkinTimeout(short, 30*time.Second))
}

// TestCoreStartPassesNoNotify pins that a child agent starts without herdr
// notifications, so herdr-core cannot type parent notes into the run terminal.
func TestCoreStartPassesNoNotify(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	adapter, err := runner.Wrap(fakeAdapter{name: "claude"}, "worker")
	require.NoError(t, err)

	_, err = adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Stdout: &strings.Builder{},
	})
	require.NoError(t, err)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Contains(t, run[0], "--no-notify")
}

// TestEnvWithoutStripsKey pins the environment filter the sender-tag fix uses:
// every entry for the key goes, and other entries stay in order.
func TestEnvWithoutStripsKey(t *testing.T) {
	t.Parallel()
	environ := []string{
		"PATH=/bin",
		"HC_TERMINAL_ID=t16",
		"HC_TERMINAL_ID=t20",
		"HOME=/home/me",
	}
	assert.Equal(t, []string{"PATH=/bin", "HOME=/home/me"},
		envWithout(environ, "HC_TERMINAL_ID"))
	assert.Empty(t, envWithout([]string{"HC_TERMINAL_ID=t16"}, "HC_TERMINAL_ID"))
	assert.Equal(t, []string{"PATH=/bin"}, envWithout([]string{"PATH=/bin"}, "HC_TERMINAL_ID"))
}

// TestHCEnvironStripsTerminalIDForSendAndWait pins which hc commands lose
// HC_TERMINAL_ID: only send and wait, so herdr-core treats them as untagged
// callers. Everything else keeps the run terminal.
func TestHCEnvironStripsTerminalIDForSendAndWait(t *testing.T) {
	t.Parallel()
	environ := []string{"PATH=/bin", "HC_TERMINAL_ID=t16"}
	kept := []string{"PATH=/bin", "HC_TERMINAL_ID=t16"}
	stripped := []string{"PATH=/bin"}

	cases := []struct {
		args []string
		want []string
	}{
		{args: []string{"send", "--wait", "worker", "go"}, want: stripped},
		{args: []string{"wait", "worker", "--json"}, want: stripped},
		{args: []string{"run", "--bg", "--no-notify"}, want: kept},
		{args: []string{"get", "worker", "--json"}, want: kept},
		{args: []string{"read", "worker", "--lines", "10"}, want: kept},
		{args: []string{"kill", "worker", "--json"}, want: kept},
		{args: []string{"rm", "worker", "--json"}, want: kept},
		{args: []string{"ls", "--json"}, want: kept},
		{args: []string{"label", "worker", "gv.warm=1", "--json"}, want: kept},
		{args: nil, want: kept},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, hcEnviron(tc.args, environ), "hc %v", tc.args)
	}
}
