package orchestrate_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// recordedTurn is one harness turn and the step the state file held when it
// started.
type recordedTurn struct {
	kind  string
	phase int
	saved string
}

// checkpointStep is the saved step at one task or phase checkpoint.
type checkpointStep struct {
	kind  orchestrate.EventKind
	lane  int
	saved string
}

// stepObserver reads the state file when a task or phase checkpoints, which is
// when the live step must be gone.
type stepObserver struct {
	dir string

	mu    sync.Mutex
	err   error
	steps []checkpointStep
}

func (o *stepObserver) Observe(event orchestrate.Event) {
	if event.Kind != orchestrate.EventApproved && event.Kind != orchestrate.EventHandoffDone {
		return
	}
	stored, err := orchestrate.NewStore(o.dir).Latest(runSlug)
	if err != nil {
		o.fail(err)
		return
	}
	step := stored.Step
	if event.Lane > 0 {
		if stored.Group == nil {
			o.fail(fmt.Errorf("checkpoint event names lane %d with no group", event.Lane))
			return
		}
		if event.Lane > len(stored.Group.Lanes) {
			o.fail(fmt.Errorf("checkpoint event names lane %d with %d lanes", event.Lane, len(stored.Group.Lanes)))
			return
		}
		step = stored.Group.Lanes[event.Lane-1].Step
	}
	o.mu.Lock()
	o.steps = append(o.steps, checkpointStep{kind: event.Kind, lane: event.Lane, saved: step})
	o.mu.Unlock()
}

func (o *stepObserver) fail(err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.err == nil {
		o.err = err
	}
}

// savedStep returns the step saved for a turn. A group turn belongs to the lane
// whose phase the step names.
func savedStep(req harness.Request, run *orchestrate.Run) (string, bool) {
	if run.Group == nil || req.Step.Phase == 0 {
		return run.Step, true
	}
	for _, lane := range run.Group.Lanes {
		if lane.Phase == req.Step.Phase {
			return lane.Step, true
		}
	}
	return "", false
}

// startRunWithObserver starts a new run with an event observer.
func startRunWithObserver(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	observer orchestrate.Observer,
) (*orchestrate.Run, string, error) {
	t.Helper()
	out := &syncBuffer{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Observer: observer,
		Now:      func() time.Time { return fixedNow },
		Stdout:   out,
		Stderr:   out,
	})
	return run, out.String(), err
}

func TestRunSavesStepBeforeTurnsAndClearsAtCheckpoints(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	verifyState := filepath.Join(dir, "verify-step.json")
	cfg.Implement.Verify = gateConfig(fmt.Sprintf(
		`cd %q && cp .good-vibes/runs/*/state.json %q`,
		dir,
		verifyState,
	))

	var mu sync.Mutex
	var turns []recordedTurn
	fake := &fakeHarness{}
	fake.onRequest = func(req harness.Request) error {
		stored, err := orchestrate.NewStore(dir).Latest(runSlug)
		if err != nil {
			return err
		}
		saved, ok := savedStep(req, stored)
		if !ok {
			return fmt.Errorf("no saved step for %s in phase %d", req.Step.Kind, req.Step.Phase)
		}
		mu.Lock()
		turns = append(turns, recordedTurn{kind: req.Step.Kind, phase: req.Step.Phase, saved: saved})
		mu.Unlock()
		return nil
	}
	observer := &stepObserver{dir: dir}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	mu.Lock()
	captured := append([]recordedTurn(nil), turns...)
	mu.Unlock()
	require.NotEmpty(t, captured)
	for _, turn := range captured {
		assert.Equal(t, turn.kind, turn.saved, "the state file names the turn about to run")
	}

	verifySnapshot := orchestrate.Run{}
	content, readErr := os.ReadFile(verifyState) //nolint:gosec // test temp dir
	require.NoError(t, readErr)
	require.NoError(t, json.Unmarshal(content, &verifySnapshot))
	assert.Equal(t, orchestrate.StepVerify, verifySnapshot.Step, "verify runs with its own step")

	observer.mu.Lock()
	checkpoints := append([]checkpointStep(nil), observer.steps...)
	observerErr := observer.err
	observer.mu.Unlock()
	require.NoError(t, observerErr)
	require.NotEmpty(t, checkpoints)
	for _, checkpoint := range checkpoints {
		assert.Empty(t, checkpoint.saved, "checkpoint %s clears the live step", checkpoint.kind)
	}

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Empty(t, stored.Step, "a finished run keeps no live step")
}

func TestRunSavesStepInParallelLanes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2

	var mu sync.Mutex
	var turns []recordedTurn
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	fake.onRequest = func(req harness.Request) error {
		stored, err := orchestrate.NewStore(dir).Latest(runSlug)
		if err != nil {
			return err
		}
		saved, ok := savedStep(req, stored)
		if !ok {
			return fmt.Errorf("no saved step for %s in phase %d", req.Step.Kind, req.Step.Phase)
		}
		mu.Lock()
		turns = append(turns, recordedTurn{kind: req.Step.Kind, phase: req.Step.Phase, saved: saved})
		mu.Unlock()
		return nil
	}
	observer := &stepObserver{dir: dir}

	run, output, err := startRunWithObserver(t, dir, cfg, fake, observer)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	mu.Lock()
	captured := append([]recordedTurn(nil), turns...)
	mu.Unlock()
	require.NotEmpty(t, captured)
	phases := map[int]bool{}
	for _, turn := range captured {
		assert.Equal(t, turn.kind, turn.saved,
			"lane for phase %d saved the turn about to run", turn.phase)
		phases[turn.phase] = true
	}
	assert.True(t, phases[1], "phase 1's lane recorded a step")
	assert.True(t, phases[2], "phase 2's lane recorded a step")

	observer.mu.Lock()
	checkpoints := append([]checkpointStep(nil), observer.steps...)
	observerErr := observer.err
	observer.mu.Unlock()
	require.NoError(t, observerErr)
	require.NotEmpty(t, checkpoints)
	for _, checkpoint := range checkpoints {
		assert.Empty(t, checkpoint.saved, "checkpoint in lane %d clears the live step", checkpoint.lane)
	}
}

func TestRunSavesBlockedReviewStep(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockReviewerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.Equal(t, orchestrate.Stopped, run.Status)
	assert.Equal(t, orchestrate.StepTaskReview, run.Step)
	assert.Equal(t, "reviewer-1", run.Pending)

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, orchestrate.StepTaskReview, stored.Step, "the stopped turn keeps its step")
	assert.Equal(t, "reviewer-1", stored.Pending)
}

func TestRunResumeSavesStepForEachTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{blockWorkerCall: 1}

	stopped, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.StepTask, stopped.Step)

	storedStop, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Equal(t, orchestrate.StepTask, storedStop.Step, "the stopped worker turn keeps its step")

	var mu sync.Mutex
	var turns []recordedTurn
	resumed := &fakeHarness{}
	resumed.onRequest = func(req harness.Request) error {
		stored, err := orchestrate.NewStore(dir).Latest(runSlug)
		if err != nil {
			return err
		}
		saved, ok := savedStep(req, stored)
		if !ok {
			return fmt.Errorf("no saved step for %s in phase %d", req.Step.Kind, req.Step.Phase)
		}
		mu.Lock()
		turns = append(turns, recordedTurn{kind: req.Step.Kind, phase: req.Step.Phase, saved: saved})
		mu.Unlock()
		return nil
	}

	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)

	mu.Lock()
	captured := append([]recordedTurn(nil), turns...)
	mu.Unlock()
	require.NotEmpty(t, captured)
	for _, turn := range captured {
		assert.Equal(t, turn.kind, turn.saved, "a resumed turn saves its step before it runs")
	}

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	assert.Empty(t, stored.Step, "the resumed run clears the step at its last checkpoint")
}
