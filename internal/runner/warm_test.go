package runner

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
)

// waitSpare waits for a role's spare to finish starting.
func waitSpare(t *testing.T, runner *Runner, role string) *warmSpare {
	t.Helper()
	spare := runner.pendingSpare(role)
	require.NotNil(t, spare, "role %s has no spare", role)
	select {
	case <-spare.ready:
	case <-time.After(5 * time.Second):
		t.Fatalf("spare for %s did not start", role)
	}
	return spare
}

func TestWarmStartsSpareUnderAlternateName(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	req := harness.Request{Dir: runner.worktree, Model: "top", Permissions: harness.Edit}

	runner.Warm(context.Background(), "worker", inner, req)
	spare := waitSpare(t, runner, "worker")

	base := agentName("rate-limit-api", "worker", 2)
	alt := spareName("rate-limit-api", "worker", 2)
	assert.Equal(t, alt, spare.name)
	assert.NotEqual(t, base, spare.name)

	run := fake.callsMatching("run")
	require.Len(t, run, 1)
	assert.Equal(t, spare.name, flagValue(run[0], "--name"))
	assert.Equal(t, "1", labelValue(run[0], "gv.warm"))
	assert.Empty(t, fake.callsMatching("send"), "a warm spare is not prompted")
	require.NoError(t, runner.Close(context.Background()))
}

func TestWarmAdoptsSpareAndStopsOldAgent(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	first, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "one", Model: "top",
	})
	require.NoError(t, err)
	old := first.Agent
	require.Equal(t, agentName("rate-limit-api", "worker", 2), old)

	runner.Warm(context.Background(), "worker", inner,
		harness.Request{Dir: runner.worktree, Model: "top", Permissions: harness.Edit})
	spare := waitSpare(t, runner, "worker")

	second, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "two", Model: "top", Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.Equal(t, spare.name, second.Agent)
	assert.NotEmpty(t, second.Session)

	run := fake.callsMatching("run")
	require.Len(t, run, 2, "the spare replaces the start of a new agent")
	assert.Equal(t, old, flagValue(run[0], "--name"))
	assert.Equal(t, spare.name, flagValue(run[1], "--name"))

	send := fake.callsMatching("send")
	require.Len(t, send, 2)
	assert.Equal(t, spare.name, send[1][len(send[1])-2], "the spare takes the turn")

	labels := fake.callsMatching("label")
	require.Len(t, labels, 1)
	assert.Equal(t, []string{"label", spare.name, "gv.warm=0", "--json"}, labels[0])

	// The old agent stops without holding up the prompt.
	require.Eventually(t, func() bool {
		for _, call := range fake.callsMatching("kill") {
			if call[1] == old {
				return true
			}
		}
		return false
	}, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		_, live := fake.terminals[old]
		return !live
	}, 5*time.Second, time.Millisecond)
}

func TestWarmMismatchDiscardsSpareAndStartsFresh(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	warmInner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	runner.Warm(context.Background(), "worker", warmInner,
		harness.Request{Dir: runner.worktree, Model: "top", Permissions: harness.Edit})
	spare := waitSpare(t, runner, "worker")

	runInner := fakeAdapter{name: "claude", args: []string{"--model", "fast"}}
	adapter, err := runner.Wrap(runInner, "worker")
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Model: "fast", Permissions: harness.Edit,
	})
	require.NoError(t, err)

	base := agentName("rate-limit-api", "worker", 2)
	assert.Equal(t, base, result.Agent, "a mismatched spare is not adopted")

	run := fake.callsMatching("run")
	require.Len(t, run, 2)
	assert.Equal(t, spare.name, flagValue(run[0], "--name"))
	assert.Equal(t, base, flagValue(run[1], "--name"))

	kills := fake.callsMatching("kill")
	require.Len(t, kills, 1)
	assert.Equal(t, spare.name, kills[0][1], "the mismatched spare is stopped")
	assert.Nil(t, runner.pendingSpare("worker"))
}

// TestWarmMismatchedEnvDiscardsSpare checks a spare built with another
// environment is never adopted, because it would run with the wrong config.
func TestWarmMismatchedEnvDiscardsSpare(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	warmInner := fakeAdapter{
		name: "opencode",
		args: []string{"--standalone"},
		env:  []string{"OPENCODE_CONFIG_CONTENT=first"},
	}
	runner.Warm(context.Background(), "worker", warmInner,
		harness.Request{Dir: runner.worktree, Permissions: harness.Edit})
	spare := waitSpare(t, runner, "worker")

	runInner := fakeAdapter{
		name: "opencode",
		args: []string{"--standalone"},
		env:  []string{"OPENCODE_CONFIG_CONTENT=second"},
	}
	adapter, err := runner.Wrap(runInner, "worker")
	require.NoError(t, err)
	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Permissions: harness.Edit,
	})
	require.NoError(t, err)

	base := agentName("rate-limit-api", "worker", 2)
	assert.Equal(t, base, result.Agent, "a spare with another env is not adopted")

	run := fake.callsMatching("run")
	require.Len(t, run, 2)
	assert.Equal(t, spare.name, flagValue(run[0], "--name"))
	assert.Equal(t, base, flagValue(run[1], "--name"))

	kills := fake.callsMatching("kill")
	require.Len(t, kills, 1)
	assert.Equal(t, spare.name, kills[0][1], "the mismatched spare is stopped")
	assert.Nil(t, runner.pendingSpare("worker"))
}

func TestWarmAwaitsStartingSpare(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	gate := make(chan struct{})
	role := "worker"
	name := spareName("rate-limit-api", role, 2)
	fake.runGate[name] = gate
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{name: "claude", args: []string{"--model", "top"}}
	adapter, err := runner.Wrap(inner, role)
	require.NoError(t, err)

	runner.Warm(context.Background(), role, inner,
		harness.Request{Dir: runner.worktree, Model: "top", Permissions: harness.Edit})
	require.NotNil(t, runner.pendingSpare(role))

	type outcome struct {
		result harness.Result
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := adapter.Run(context.Background(), harness.Request{
			Dir: runner.worktree, Prompt: "go", Model: "top", Permissions: harness.Edit,
		})
		done <- outcome{result: result, err: err}
	}()

	// The turn waits on the spare instead of starting a second agent.
	assert.Eventually(t, func() bool {
		return len(fake.callsMatching("run")) == 1
	}, 2*time.Second, time.Millisecond)
	assert.Len(t, fake.callsMatching("run"), 1)

	close(gate)
	select {
	case got := <-done:
		require.NoError(t, got.err)
		assert.Equal(t, name, got.result.Agent)
	case <-time.After(5 * time.Second):
		t.Fatal("the turn never adopted the starting spare")
	}
	assert.Len(t, fake.callsMatching("run"), 1, "the spare is started once")
}

func TestWarmBlockedSpareIsUnpromptedBlock(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.startStatus = statusBlocked
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{name: "claude"}
	adapter, err := runner.Wrap(inner, "worker")
	require.NoError(t, err)

	runner.Warm(context.Background(), "worker", inner,
		harness.Request{Dir: runner.worktree, Permissions: harness.Edit})
	spare := waitSpare(t, runner, "worker")

	result, err := adapter.Run(context.Background(), harness.Request{
		Dir: runner.worktree, Prompt: "go", Permissions: harness.Edit,
	})
	require.NoError(t, err)
	assert.True(t, result.Blocked)
	assert.False(t, result.Prompted, "the prompt never reached the blocked spare")
	assert.Equal(t, spare.name, result.Agent)
	assert.Empty(t, fake.callsMatching("send"))
}

func TestCloseStopsEverySpare(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	runner := newCoreRunner(t, fake)
	inner := fakeAdapter{name: "claude"}
	req := harness.Request{Dir: runner.worktree, Permissions: harness.Edit}

	runner.Warm(context.Background(), "worker", inner, req)
	runner.Warm(context.Background(), "reviewer-1", inner, req)
	runner.Warm(context.Background(), "reviewer-2", inner, req)
	require.NotNil(t, waitSpare(t, runner, "worker"))
	require.NotNil(t, waitSpare(t, runner, "reviewer-1"))
	require.NotNil(t, waitSpare(t, runner, "reviewer-2"))

	require.NoError(t, runner.Close(context.Background()))
	for _, role := range []string{"worker", "reviewer-1", "reviewer-2"} {
		assert.Nil(t, runner.pendingSpare(role), role)
	}

	var killed []string
	for _, call := range fake.callsMatching("kill") {
		killed = append(killed, call[1])
	}
	assert.ElementsMatch(t, []string{
		spareName("rate-limit-api", "worker", 2),
		spareName("rate-limit-api", "reviewer-1", 2),
		spareName("rate-limit-api", "reviewer-2", 2),
	}, killed)

	require.NoError(t, runner.Close(context.Background()), "closing twice is safe")
}

func TestNewSweepsWarmAgents(t *testing.T) {
	t.Parallel()
	fake := newFakeHC()
	fake.addAgentWithLabels("old-spare", "claude", statusIdle, "", map[string]string{
		"gv.run": "run-1", "gv.warm": "1",
	})
	fake.addAgentWithLabels("other-run-spare", "claude", statusIdle, "", map[string]string{
		"gv.run": "run-2", "gv.warm": "1",
	})
	fake.addAgentWithLabels("live-worker", "claude", statusIdle, "", map[string]string{
		"gv.run": "run-1",
	})

	newCoreRunner(t, fake)

	kills := fake.callsMatching("kill")
	require.Len(t, kills, 1)
	assert.Equal(t, "old-spare", kills[0][1])

	fake.mu.Lock()
	defer fake.mu.Unlock()
	assert.NotContains(t, fake.terminals, "old-spare")
	assert.Contains(t, fake.terminals, "other-run-spare")
	assert.Contains(t, fake.terminals, "live-worker")
}

func TestSpareNameFitsAndDiffers(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"change", "tui-implement-view", "a-very-long-change-slug-for-truncation"} {
		for _, role := range []string{"worker-p1", "reviewer-1-p12", "final-reviewer-2"} {
			base := agentName(change, role, 2)
			alt := spareName(change, role, 2)
			assert.NotEqual(t, base, alt, change+" "+role)
			assert.LessOrEqual(t, len(base), agentNameLimit, change+" "+role)
			assert.LessOrEqual(t, len(alt), agentNameLimit, change+" "+role)
			assert.NotContains(t, alt, "--")
		}
	}
}
