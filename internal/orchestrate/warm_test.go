package orchestrate_test

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

const warmOnePhaseTwoTaskDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Second task
`

const warmTwoPhaseDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task

### Phase 2: API

- [ ] Second task
`

const warmDocsNoneDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] First task
- [ ] Docs: none (test)

### Phase 2: API

- [ ] Second task
`

const warmOneTaskDesign = `# Design: Rate limit the API

## Context

Traffic is uneven.

## Approach

Count per key.

## Verification

Integration test with Redis.

## Risks

Limits can be too tight.

## TODO

### Phase 1: Storage

- [ ] Only task
`

// warmCall is one role the lane asked the warmer to start.
type warmCall struct {
	role   string
	model  string
	effort string
	dir    string
}

// fakeWarmer records the lane's warm-ahead calls and its closes.
type fakeWarmer struct {
	mu     sync.Mutex
	calls  []warmCall
	closes int
}

func (f *fakeWarmer) Warm(_ context.Context, role string, _ harness.Adapter, req harness.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, warmCall{
		role: role, model: req.Model, effort: req.Effort, dir: req.Dir,
	})
}

func (f *fakeWarmer) Close(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closes++
	return nil
}

// callsFor returns the calls for one role.
func (f *fakeWarmer) callsFor(role string) []warmCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []warmCall
	for _, call := range f.calls {
		if call.role == role {
			out = append(out, call)
		}
	}
	return out
}

// snapshot returns the calls and close count.
func (f *fakeWarmer) snapshot() ([]warmCall, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]warmCall(nil), f.calls...), f.closes
}

// closeCount returns how many times the run closed the warmer.
func (f *fakeWarmer) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closes
}

// startWarmRun starts a new run with an injected warmer and optional roster.
func startWarmRun(
	ctx context.Context,
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	roster []orchestrate.PhaseLineup,
	warm *fakeWarmer,
) (*orchestrate.Run, error) {
	t.Helper()
	opts := orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Roster:     roster,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: io.Discard,
		Stderr: io.Discard,
	}
	orchestrate.SetWarmer(&opts, warm)
	return orchestrate.Start(ctx, opts)
}

func TestWarmAheadNextTaskInPhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	fake := &fakeHarness{}
	warm := &fakeWarmer{}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	calls, closes := warm.snapshot()
	assert.Equal(t, 1, closes, "the run closes its warmer once")
	require.NotEmpty(t, calls)
	workerCalls := warm.callsFor("worker-p1")
	require.Len(t, workerCalls, 1, "only the first task has a later task to warm")
	assert.Empty(t, warm.callsFor("worker-p2"), "a one-phase run warms no second phase")
	assert.NotEmpty(t, warm.callsFor("reviewer-1-p1"), "task cadence warms the reviewer")
	assert.Contains(t, workerCalls[0].dir, ".good-vibes/worktrees", "the spare starts in the run worktree")
}

func TestWarmAheadCarriesRoleEffort(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	cfg.Implement.Worker = "fake#medium"
	cfg.Implement.Reviewers = []string{"fake#high"}
	fake := &fakeHarness{}
	warm := &fakeWarmer{}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	workerCalls := warm.callsFor("worker-p1")
	require.Len(t, workerCalls, 1)
	assert.Equal(t, "medium", workerCalls[0].effort, "the spare matches the worker role's effort")
	reviewerCalls := warm.callsFor("reviewer-1-p1")
	require.NotEmpty(t, reviewerCalls)
	for _, call := range reviewerCalls {
		assert.Equal(t, "high", call.effort, "the spare matches the reviewer role's effort")
	}
}

func TestWarmAheadNextPhaseRosterAtLastTask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmTwoPhaseDesign)
	fake := &fakeHarness{}
	warm := &fakeWarmer{}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:   1,
			Worker:  orchestrate.Role{Harness: "fake"},
			Cadence: config.CadenceChange,
		},
		{
			Phase:   2,
			Worker:  orchestrate.Role{Harness: "fake", Model: "next-model"},
			Cadence: config.CadenceChange,
		},
	}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, roster, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	calls := warm.callsFor("worker-p2")
	require.Len(t, calls, 1, "the phase's last task warms the next phase's worker")
	assert.Equal(t, "next-model", calls[0].model, "the spare uses the next phase's roster model")
	assert.Empty(t, warm.callsFor("worker-p1"), "the last phase task has no later task in its phase")
}

func TestWarmAheadSkipsDocsNoneTask(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmDocsNoneDesign)
	fake := &fakeHarness{}
	warm := &fakeWarmer{}
	roster := []orchestrate.PhaseLineup{
		{
			Phase:   1,
			Worker:  orchestrate.Role{Harness: "fake"},
			Cadence: config.CadenceChange,
		},
		{
			Phase:   2,
			Worker:  orchestrate.Role{Harness: "fake", Model: "next-model"},
			Cadence: config.CadenceChange,
		},
	}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, roster, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	calls := warm.callsFor("worker-p2")
	require.Len(t, calls, 1, "a Docs: none task runs no worker, so the next phase is next")
	assert.Equal(t, "next-model", calls[0].model)
}

func TestWarmAheadNothingBeforeFinalGate(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOneTaskDesign)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake"}
	fake := &fakeHarness{}
	warm := &fakeWarmer{}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate, "the final gate ran")

	calls, closes := warm.snapshot()
	assert.Empty(t, calls, "the last phase warms no worker and change cadence warms no reviewer")
	assert.Equal(t, 1, closes)
}

func TestWarmAheadFixRoundKeepsLiveWorker(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	fake := &fakeHarness{}
	warm := &fakeWarmer{}
	reviews := 0
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "review-t1-") {
			return nil
		}
		reviews++
		if reviews == 1 {
			return writeVerdict(path, "changes", "- keep the worker conversation")
		}
		return nil
	}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.NoError(t, err)
	require.Equal(t, orchestrate.Done, run.Status)

	fake.mu.Lock()
	var taskTurns []harness.Request
	for _, request := range fake.workerRequests {
		if request.Step.Kind == orchestrate.StepTask && request.Step.Task == 1 {
			taskTurns = append(taskTurns, request)
		}
	}
	fake.mu.Unlock()
	require.Len(t, taskTurns, 2, "the rejected review adds one fix turn")
	assert.Equal(t, "worker-session", taskTurns[1].Session, "the fix round reuses the worker conversation")
	assert.GreaterOrEqual(t, len(warm.callsFor("worker-p1")), 2,
		"the settled fix turn warms the next task again")
	assert.Equal(t, 1, warm.closeCount())
}

func TestWarmAheadBlockedWorkerWarmsNothing(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	fake := &fakeHarness{blockWorkerCall: 1}
	warm := &fakeWarmer{}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.Error(t, err)
	require.ErrorIs(t, err, orchestrate.ErrStopped)
	assert.Equal(t, orchestrate.Stopped, run.Status)

	calls, closes := warm.snapshot()
	assert.Empty(t, calls, "a blocked turn never settles, so nothing warms")
	assert.Equal(t, 1, closes, "a stop still closes the warmer")
}

func TestWarmAheadClosesOnContextCancel(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	ctx, cancel := context.WithCancel(context.Background())
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, _ harness.Request) error {
		cancel()
		return nil
	}
	warm := &fakeWarmer{}

	run, err := startWarmRun(ctx, t, dir, cfg, fake, nil, warm)
	require.Error(t, err)
	require.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, 1, warm.closeCount(), "a canceled run closes its warmer")
}

func TestWarmAheadClosesOnFinish(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, warmOnePhaseTwoTaskDesign)
	fake := &fakeHarness{}
	warm := &fakeWarmer{}

	run, err := startWarmRun(context.Background(), t, dir, cfg, fake, nil, warm)
	require.NoError(t, err)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, warm.closeCount())
}
