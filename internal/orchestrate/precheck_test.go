package orchestrate_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// preCheckCall records one injected readiness command.
type preCheckCall struct {
	dir     string
	command string
}

// recordPreChecks returns an exec that records each command and answers with
// one fixed result.
func recordPreChecks(calls *[]preCheckCall, runErr error, output string) implement.PreCheckExec {
	return func(_ context.Context, dir, command string) (string, error) {
		*calls = append(*calls, preCheckCall{dir: dir, command: command})
		return output, runErr
	}
}

// startWithPreChecks starts or resumes a run with an injected readiness exec.
func startWithPreChecks(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	plan *orchestrate.ResumePlan,
	exec implement.PreCheckExec,
) (*orchestrate.Run, string, error) {
	t.Helper()
	return startWithPreCheckContext(context.Background(), t, dir, cfg, fake, plan, exec)
}

// startWithPreCheckContext is startWithPreChecks with a caller context, so a
// test can cancel a run while a per-turn check runs.
func startWithPreCheckContext(
	ctx context.Context,
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	plan *orchestrate.ResumePlan,
	exec implement.PreCheckExec,
) (*orchestrate.Run, string, error) {
	t.Helper()
	return startWithPreCheckClock(ctx, t, dir, cfg, fake, plan, exec,
		func() time.Time { return fixedNow })
}

// startWithPreCheckClock is startWithPreCheckContext with a caller-owned clock,
// so a test can move time forward without sleeping.
func startWithPreCheckClock(
	ctx context.Context,
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	plan *orchestrate.ResumePlan,
	exec implement.PreCheckExec,
	now func() time.Time,
) (*orchestrate.Run, string, error) {
	t.Helper()
	out := &strings.Builder{}
	run, err := orchestrate.Start(ctx, orchestrate.Options{
		ProjectDir:   dir,
		Config:       cfg,
		Slug:         runSlug,
		Mode:         "careful",
		Plan:         plan,
		PreCheckExec: exec,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    now,
		Stdout: out,
		Stderr: out,
	})
	return run, out.String(), err
}

func preCheckConfig(commands ...string) map[string]config.PreCheckConfig {
	checks := make(map[string]config.PreCheckConfig, len(commands))
	for _, command := range commands {
		checks[command] = config.PreCheckConfig{Run: command, Remedy: "Fix " + command + "."}
	}
	return checks
}

func TestStartRunsPreChecksOnceOnEveryStart(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = preCheckConfig("focus", "tools")
	var calls []preCheckCall
	exec := recordPreChecks(&calls, nil, "")
	fake := &fakeHarness{}

	run, output, err := startWithPreChecks(t, dir, cfg, fake, nil, exec)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	require.Len(t, calls, 2, "each enabled check runs exactly once per attempt")
	assert.Equal(t, preCheckCall{dir: dir, command: "focus"}, calls[0])
	assert.Equal(t, preCheckCall{dir: dir, command: "tools"}, calls[1])
	assert.DirExists(t, runWorktree(t, dir), "a passing start reaches the existing run setup")
	assert.NotZero(t, fake.workerCount())
}

func TestStartPreCheckFailureCreatesNoRunOrWorktree(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall
	exec := recordPreChecks(&calls, errors.New("exit status 1"), "focus gate denied this change")
	fake := &fakeHarness{}

	run, _, err := startWithPreChecks(t, dir, cfg, fake, nil, exec)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Contains(t, err.Error(), "focus: exit status 1")
	assert.Contains(t, err.Error(), "focus gate denied this change")
	assert.Contains(t, err.Error(), "next: Fix focus.")
	assert.Nil(t, run)
	assert.Len(t, calls, 1)
	assert.Zero(t, fake.workerCount(), "no worker turn starts after a failed check")
	assert.NoDirExists(t, filepath.Join(dir, ".good-vibes", "worktrees"))
	runs, listErr := orchestrate.NewStore(dir).List()
	require.NoError(t, listErr)
	assert.Empty(t, runs, "a failed check creates no run record")
	proposal, loadErr := change.LoadProposal(filepath.Join(dir, "changes", runSlug, "proposal.md"))
	require.NoError(t, loadErr)
	assert.Equal(t, change.StatusDesigned, proposal.Meta.Status)
}

func TestStartDependencyGateRunsBeforePreChecks(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = preCheckConfig("focus")
	require.NoError(t, fsx.WriteFile(filepath.Join(dir, "changes", "dep", "proposal.md"), []byte(`---
slug: dep
status: designed
created: "2026-10-28"
---
# Dep

## Context

Waiting on this change.
`)))
	path := filepath.Join(dir, "changes", runSlug, "proposal.md")
	data, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	text := strings.Replace(
		string(data),
		"created: \"2026-10-28\"",
		"created: \"2026-10-28\"\ndepends_on: [dep]",
		1,
	)
	require.NotEqual(t, string(data), text, "proposal has a created line")
	require.NoError(t, fsx.WriteFile(path, []byte(text)))
	gitRun(t, dir, "add", "-A")
	gitRun(t, dir, "commit", "-q", "-m", "add dependency")
	var calls []preCheckCall

	_, _, err = startWithPreChecks(t, dir, cfg, &fakeHarness{}, nil,
		recordPreChecks(&calls, nil, ""))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "depends on unfinished changes:")
	assert.Contains(t, err.Error(), "dep (designed)")
	assert.Empty(t, calls, "the dependency gate wins without running a pre-check")
}

func TestStartPreCheckRunsOncePerAttempt(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall
	exec := recordPreChecks(&calls, errors.New("not ready"), "")

	_, _, err := startWithPreChecks(t, dir, cfg, &fakeHarness{}, nil, exec)
	require.Error(t, err)
	require.Len(t, calls, 1)

	_, _, err = startWithPreChecks(t, dir, cfg, &fakeHarness{}, nil, exec)
	require.Error(t, err)
	assert.Len(t, calls, 2, "a second attempt runs the check once more, not zero or twice")
}

func TestResumePreCheckFailureLeavesSavedRunUnchanged(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	statePath := filepath.Join(dir, ".good-vibes", "runs", stopped.ID, "state.json")
	before, readErr := os.ReadFile(statePath) //nolint:gosec // test temp dir
	require.NoError(t, readErr)

	// A resume reads the current merged checks, not the saved run settings.
	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall
	exec := recordPreChecks(&calls, errors.New("exit status 1"), "focus gate denied this change")
	fake := &fakeHarness{}
	plan := loadResumePlan(t, dir, cfg, stopped.ID)

	resumed, output, err := startWithPreChecks(t, dir, cfg, fake, plan, exec)

	require.Error(t, err, output)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Len(t, calls, 1)
	assert.Equal(t, preCheckCall{dir: dir, command: "focus"}, calls[0])
	assert.Zero(t, fake.workerCount(), "no worker turn settles on a failed resume")
	after, readErr := os.ReadFile(statePath) //nolint:gosec // test temp dir
	require.NoError(t, readErr)
	assert.Equal(t, string(before), string(after), "the saved run is unchanged")
	assert.Nil(t, resumed)
	assert.DirExists(t, runWorktree(t, dir), "the resume keeps its existing worktree")
}

func startWithEachTurnCheck(t *testing.T, cfg config.Config) config.Config {
	t.Helper()
	cfg.Implement.PreChecks = map[string]config.PreCheckConfig{
		"focus": {Run: "focus", Remedy: "Fix focus.", EachTurn: true},
	}
	return cfg
}

func TestEachTurnPreCheckStopsBeforeNextWorkerTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg = startWithEachTurnCheck(t, cfg)
	cfg.Implement.Wait.Timeout = "0s"
	var calls []preCheckCall
	exec := func(_ context.Context, checkDir, command string) (string, error) {
		calls = append(calls, preCheckCall{dir: checkDir, command: command})
		if len(calls) == 3 {
			return "focus gate closed", errors.New("exit status 1")
		}
		return "", nil
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreChecks(t, dir, cfg, fake, nil, exec)

	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Contains(t, err.Error(), "focus: exit status 1")
	assert.Contains(t, err.Error(), "focus gate closed")
	assert.Contains(t, err.Error(), "next: Fix focus.")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, 1, fake.workerCount(), "the second worker turn never starts")
	require.Len(t, calls, 3, "one start pass and one check before each of two turns")
	assert.Equal(t, preCheckCall{dir: dir, command: "focus"}, calls[0])
	assert.Equal(t, preCheckCall{dir: runWorktree(t, dir), command: "focus"}, calls[1])
	assert.Equal(t, preCheckCall{dir: runWorktree(t, dir), command: "focus"}, calls[2])

	var resumedCalls []preCheckCall
	resumed, output, err := startWithPreChecks(
		t,
		dir,
		cfg,
		&fakeHarness{},
		loadResumePlan(t, dir, cfg, run.ID),
		recordPreChecks(&resumedCalls, nil, ""),
	)

	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Equal(t, run.ID, resumed.ID)
	assert.Equal(t, preCheckCall{dir: dir, command: "focus"}, resumedCalls[0])
	assert.Equal(t, preCheckCall{dir: runWorktree(t, dir), command: "focus"}, resumedCalls[1],
		"the resume reruns the same turn and its per-turn check")
}

func TestPreCheckWithoutEachTurnRunsOnlyAtStart(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall
	exec := func(_ context.Context, checkDir, command string) (string, error) {
		calls = append(calls, preCheckCall{dir: checkDir, command: command})
		if len(calls) > 1 {
			return "focus gate closed", errors.New("exit status 1")
		}
		return "", nil
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreChecks(t, dir, cfg, fake, nil, exec)

	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, []preCheckCall{{dir: dir, command: "focus"}}, calls,
		"a check without each_turn never runs before a worker turn")
	assert.Equal(t, 2, fake.workerCount())
}

func TestEachTurnPreCheckTimeoutStopsBeforeWorkerTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.PreChecks = map[string]config.PreCheckConfig{
		"focus": {Run: "focus", Remedy: "Fix focus.", Timeout: "10ms", EachTurn: true},
	}
	cfg.Implement.Wait.Timeout = "0s"
	calls := 0
	exec := func(ctx context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "", nil
		}
		<-ctx.Done()
		return "focus probe hung", ctx.Err()
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreChecks(t, dir, cfg, fake, nil, exec)

	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, err.Error(), "focus: timed out after 10ms")
	assert.Contains(t, err.Error(), "focus probe hung")
	assert.Contains(t, err.Error(), "next: Fix focus.")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Zero(t, fake.workerCount(), "a timed-out check stops before the turn")
	assert.Equal(t, 2, calls)
}

func TestEachTurnPreCheckHoldsUntilItPasses(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg = startWithEachTurnCheck(t, cfg)
	cfg.Implement.Wait.Timeout = "1h"
	cfg.Implement.Wait.Poll = "2ms"

	calls := 0
	failures := 0
	var holds []orchestrate.Hold
	var blocker orchestrate.Blocker
	exec := func(context.Context, string, string) (string, error) {
		calls++
		if calls >= 3 {
			saved, err := orchestrate.NewStore(dir).Latest(runSlug)
			require.NoError(t, err)
			require.NotNil(t, saved.Hold)
			holds = append(holds, *saved.Hold)
			require.NotNil(t, saved.Blocker)
			blocker = *saved.Blocker
		}
		if calls == 1 || calls >= 4 {
			return "", nil
		}
		failures++
		return "focus gate closed", errors.New("exit status 1")
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreCheckClock(
		context.Background(), t, dir, cfg, fake, nil, exec, time.Now,
	)

	require.NoError(t, err, output)
	assert.Equal(t, 2, failures, "the check fails twice then passes")
	assert.Equal(t, 1, fake.workerCount(), "the held worker turn runs once")
	assert.Nil(t, run.Hold, "a passing check clears the hold")
	assert.Nil(t, run.Blocker, "a passing check clears the blocker")
	require.Len(t, holds, 2)
	assert.Equal(t, orchestrate.HoldPreCheck, holds[0].Kind)
	assert.Equal(t, "focus", holds[0].Check, "the hold names the first failing check")
	assert.Equal(t, "focus", holds[1].Check)
	assert.Equal(t, holds[0].Since, holds[1].Since, "a repeated failure keeps the hold start")
	assert.Equal(t, holds[0].Until, holds[1].Until, "a repeated failure keeps the first deadline")
	assert.Equal(t, "worker", blocker.Role)
	assert.Contains(t, blocker.Question, "focus: exit status 1")
	assert.Equal(t, "Fix focus.", blocker.Remedy)
}

func TestEachTurnPreCheckHoldDeadlineStops(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg = startWithEachTurnCheck(t, cfg)
	cfg.Implement.Wait.Timeout = "25ms"
	cfg.Implement.Wait.Poll = "2ms"

	calls := 0
	exec := func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "", nil
		}
		return "focus gate closed", errors.New("exit status 1")
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreCheckClock(
		context.Background(), t, dir, cfg, fake, nil, exec, time.Now,
	)

	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, err.Error(), "pre-checks failed:")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Zero(t, fake.workerCount(), "an expired hold never starts the turn")
	assert.Empty(t, run.Pending, "a pre-check hold never sets a prompt")
	require.NotNil(t, run.Blocker)
	assert.Equal(t, "worker", run.Blocker.Role)
	assert.Contains(t, run.Blocker.Question, "focus gate closed")
	assert.Nil(t, run.Hold, "a stop is not a live hold")
}

func TestEachTurnPreCheckCanceledContextStopsRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg = startWithEachTurnCheck(t, cfg)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	exec := func(checkCtx context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "", nil
		}
		cancel()
		return "", checkCtx.Err()
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreCheckContext(ctx, t, dir, cfg, fake, nil, exec)

	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, err.Error(), "canceled")
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Zero(t, fake.workerCount(), "a canceled check stops before the turn")
	assert.Equal(t, 2, calls)
}

func TestEachTurnPreCheckReportsSlowCheck(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg = startWithEachTurnCheck(t, cfg)
	calls := 0
	now := fixedNow
	exec := func(context.Context, string, string) (string, error) {
		calls++
		if calls == 2 {
			now = now.Add(implement.SlowPreCheckThreshold + 20*time.Millisecond)
		}
		return "", nil
	}
	fake := &fakeHarness{}

	run, output, err := startWithPreCheckClock(context.Background(), t, dir, cfg, fake, nil, exec,
		func() time.Time { return now })

	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "slow pre-check:")
	assert.Contains(t, output, "focus",
		"a slow per-turn check names itself on the run's report line")
}

func TestResumePreCheckPassContinuesRun(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	stopped, _, err := startRun(t, dir, cfg, &fakeHarness{blockWorkerCall: 1}, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped)

	cfg.Implement.PreChecks = preCheckConfig("focus")
	var calls []preCheckCall
	fake := &fakeHarness{}
	plan := loadResumePlan(t, dir, cfg, stopped.ID)

	resumed, output, err := startWithPreChecks(t, dir, cfg, fake, plan,
		recordPreChecks(&calls, nil, ""))

	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, resumed.Status)
	assert.Equal(t, stopped.ID, resumed.ID)
	assert.Equal(t, []preCheckCall{{dir: dir, command: "focus"}}, calls,
		"a resume runs the current checks again from the main project root")
	assert.NotZero(t, fake.workerCount(), "a passing resume continues the saved loop")
}
