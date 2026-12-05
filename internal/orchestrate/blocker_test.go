package orchestrate_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// blockPathFromPrompt reads the absolute request path callHarness appends to a
// turn prompt.
func blockPathFromPrompt(prompt string) string {
	_, rest, ok := strings.CutLast(prompt, "write this file:\n")
	if !ok {
		return ""
	}
	line, _, _ := strings.Cut(rest, "\n")
	return strings.TrimSpace(line)
}

// writeBlockRequest writes one explicit request at the turn's path.
func writeBlockRequest(req harness.Request, question, remedy string) error {
	path := blockPathFromPrompt(req.Prompt)
	if path == "" {
		return fmt.Errorf("prompt for %s has no block request path", req.Role)
	}
	body, err := json.Marshal(harness.BlockRequest{Question: question, Remedy: remedy})
	if err != nil {
		return err
	}
	return fsx.WriteFile(path, body)
}

// stopWatcher keeps the first EventStopped and can release a parallel turn.
type stopWatcher struct {
	mu     sync.Mutex
	event  orchestrate.Event
	seen   bool
	onStop func()
}

func (w *stopWatcher) Observe(event orchestrate.Event) {
	if event.Kind != orchestrate.EventStopped {
		return
	}
	w.mu.Lock()
	w.event = event
	w.seen = true
	w.mu.Unlock()
	if w.onStop != nil {
		w.onStop()
	}
}

func (w *stopWatcher) stopped() (orchestrate.Event, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.event, w.seen
}

// startObservedRun starts or resumes a run with an event observer.
func startObservedRun(
	t *testing.T,
	dir string,
	cfg config.Config,
	fake *fakeHarness,
	observer orchestrate.Observer,
	resume bool,
) (*orchestrate.Run, string, error) {
	t.Helper()
	var plan *orchestrate.ResumePlan
	if resume {
		plan = loadResumePlan(t, dir, cfg, "")
	}
	out := &syncBuffer{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Plan:       plan,
		Observer:   observer,
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return fake, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	return run, out.String(), err
}

func TestRunStopsOnExplicitHeadlessRequest(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
			return nil
		}
		return writeBlockRequest(req,
			"Which database should this target?",
			"Pick Postgres or SQLite and resume.",
		)
	}

	stopped, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, orchestrate.Stopped, stopped.Status)
	assert.Empty(t, stopped.Pending, "a headless turn never prompted a pane")
	require.NotNil(t, stopped.Blocker)
	assert.Equal(t, orchestrate.Blocker{
		Role:     "worker",
		Question: "Which database should this target?",
		Remedy:   "Pick Postgres or SQLite and resume.",
	}, *stopped.Blocker)
	assert.Equal(t, 1, stopped.Phase)
	assert.Equal(t, 1, stopped.Task)
	assert.Empty(t, stopped.Checkpoints, "a blocked task writes no checkpoint")
	assert.Contains(t, stopped.StopReason, "worker needs you: Which database should this target?")
	assert.NotContains(t, stopped.StopReason, "--run", "resume stays in the next-step line")
	require.NotEmpty(t, stopped.Sessions["worker"], "the ended turn's conversation is saved")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	require.NotNil(t, stored.Blocker)
	assert.Equal(t, stopped.Blocker.Question, stored.Blocker.Question)
	assert.Empty(t, stored.Pending)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	assert.Nil(t, run.Blocker)
	resumed.mu.Lock()
	require.NotEmpty(t, resumed.workerRequests)
	assert.False(t, resumed.workerRequests[0].ResumePending,
		"an ended headless turn gets a fresh prompt")
	assert.Equal(t, stopped.Sessions["worker"], resumed.workerRequests[0].Session,
		"the resume continues the saved conversation")
	resumed.mu.Unlock()
}

func TestRunPreservesRepeatedHostedBlockAndClearsOnSuccess(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocks := 0
	blocking := &fakeHarness{
		agent: "old-worker-pane",
		block: func(req harness.Request) bool {
			if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
				return false
			}
			blocks++
			return blocks <= 2
		},
		onBlock: func(req harness.Request) error {
			if blocks != 1 {
				return nil
			}
			return writeBlockRequest(req, "Which environment?", "Pick staging or prod.")
		},
	}

	first, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "worker", first.Pending)
	require.NotNil(t, first.Blocker)
	assert.Equal(t, "worker", first.Blocker.Role)
	assert.Equal(t, "old-worker-pane", first.Blocker.Agent)
	assert.Equal(t, "Which environment?", first.Blocker.Question)
	assert.Equal(t, "Pick staging or prod.", first.Blocker.Remedy)
	assert.Empty(t, first.Checkpoints)

	blockingAgain := &fakeHarness{
		agent: "new-worker-pane",
		block: func(req harness.Request) bool {
			return req.Step.Kind == orchestrate.StepTask
		},
	}
	display := &fakeDisplay{}
	second, output, err := startRun(t, dir, cfg, blockingAgain, true, display)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "worker", second.Pending, "the same in-flight turn stays pending")
	require.NotNil(t, second.Blocker)
	assert.Equal(t, "new-worker-pane", second.Blocker.Agent, "the agent name refreshes")
	assert.Equal(t, "Which environment?", second.Blocker.Question,
		"a repeated block keeps the saved question")
	assert.Equal(t, "Pick staging or prod.", second.Blocker.Remedy)
	assert.Contains(t, second.StopReason, "worker needs you: Which environment?",
		"the notification keeps the saved question on a repeated block")
	require.Len(t, display.stopped, 1)
	assert.Contains(t, display.stopped[0], "worker needs you: Which environment?",
		"the desktop and multiplexer displays get the concise blocker question")
	assert.NotContains(t, display.stopped[0], "--run", "resume stays out of the notification")
	blockingAgain.mu.Lock()
	require.NotEmpty(t, blockingAgain.workerRequests)
	assert.True(t, blockingAgain.workerRequests[0].ResumePending,
		"the resume settles the in-flight turn instead of prompting again")
	blockingAgain.mu.Unlock()

	approving := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, approving, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Empty(t, run.Pending)
	assert.Nil(t, run.Blocker, "a successful unblocked turn clears both markers")
	approving.mu.Lock()
	require.NotEmpty(t, approving.workerRequests)
	assert.True(t, approving.workerRequests[0].ResumePending)
	approving.mu.Unlock()
}

func TestRunHostedUnpromptedBlockSavesBlockerWithoutPending(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	blocking := &fakeHarness{
		agent:             "startup-dialog",
		blockBeforePrompt: true,
		block: func(req harness.Request) bool {
			return req.Step.Kind == orchestrate.StepTask
		},
		onBlock: func(req harness.Request) error {
			return writeBlockRequest(req, "Allow the worker to run tests?", "")
		},
	}

	stopped, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Empty(t, stopped.Pending, "an unprompted block never submitted the prompt")
	require.NotNil(t, stopped.Blocker)
	assert.Equal(t, "startup-dialog", stopped.Blocker.Agent)
	assert.Equal(t, "Allow the worker to run tests?", stopped.Blocker.Question)
	assert.Empty(t, stopped.Blocker.Remedy)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Blocker)
	resumed.mu.Lock()
	require.NotEmpty(t, resumed.workerRequests)
	assert.False(t, resumed.workerRequests[0].ResumePending,
		"the prompt is sent once the dialog is clear")
	resumed.mu.Unlock()
}

func TestRunParallelReviewersBlockTogether(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Reviewers = []string{"fake@alpha", "fake@beta"}
	cfg.Implement.ReviewCadence = "task"
	fake := &fakeHarness{
		block: func(req harness.Request) bool {
			return strings.HasPrefix(req.Role, "reviewer")
		},
		onBlock: func(req harness.Request) error {
			return writeBlockRequest(req, "Question for "+req.Role, "Answer the reviewer.")
		},
	}
	observer := &stopWatcher{}

	stopped, output, err := startObservedRun(t, dir, cfg, fake, observer, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Equal(t, "reviewer-1", stopped.Pending)
	require.NotNil(t, stopped.Blocker)
	assert.Equal(t, "reviewer-1", stopped.Blocker.Role,
		"the first reviewer in turn order owns the blocker")
	assert.Equal(t, "Question for reviewer-1", stopped.Blocker.Question)
	assert.Contains(t, stopped.Blocker.Agent, "reviewer-1")
	assert.Empty(t, stopped.Checkpoints)

	event, seen := observer.stopped()
	require.True(t, seen)
	require.NotNil(t, event.Blocker)
	assert.Equal(t, *stopped.Blocker, *event.Blocker,
		"EventStopped carries the stopping role's blocker")

	fake.mu.Lock()
	requests := append([]harness.Request(nil), fake.reviewerRequests...)
	fake.mu.Unlock()
	require.Len(t, requests, 2, "both reviewers ran")
	for _, request := range requests {
		path := blockPathFromPrompt(request.Prompt)
		require.NotEmpty(t, path)
		assert.NoFileExists(t, path, "each reviewer's valid request is consumed")
	}
}

func TestRunParallelLanesBlockTogether(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	release := make(chan struct{})
	var once sync.Once
	observer := &stopWatcher{onStop: func() { once.Do(func() { close(release) }) }}
	fake := &fakeHarness{
		block: func(req harness.Request) bool {
			phase := workerPhase(req)
			return phase == 1 || phase == 2
		},
		onBlock: func(req harness.Request) error {
			phase := workerPhase(req)
			if phase == 2 {
				<-release
			}
			question := fmt.Sprintf("Question for phase %d", phase)
			return writeBlockRequest(req, question, "Answer the lane.")
		},
	}

	stopped, output, err := startObservedRun(t, dir, cfg, fake, observer, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped.Group)
	require.Len(t, stopped.Group.Lanes, 2)
	laneOne := stopped.Group.Lanes[0]
	require.NotNil(t, laneOne.Blocker)
	assert.Equal(t, "worker", laneOne.Blocker.Role)
	assert.Equal(t, "Question for phase 1", laneOne.Blocker.Question)
	assert.Equal(t, "worker", laneOne.Pending)

	event, seen := observer.stopped()
	require.True(t, seen)
	assert.Equal(t, 1, event.Lane, "the event names the first lane to stop")
	require.NotNil(t, event.Blocker)
	assert.Equal(t, *laneOne.Blocker, *event.Blocker)

	fake.mu.Lock()
	requests := append([]harness.Request(nil), fake.workerRequests...)
	fake.mu.Unlock()
	paths := map[int]string{}
	for _, request := range requests {
		phase := workerPhase(request)
		if phase == 1 || phase == 2 {
			path := blockPathFromPrompt(request.Prompt)
			require.NotEmpty(t, path)
			want := filepath.Join(
				dir, ".good-vibes", "worktrees", fmt.Sprintf("%s-p%d", runSlug, phase),
			)
			assert.True(t, strings.HasPrefix(path, want+string(filepath.Separator)),
				"phase %d's request stays in its own lane worktree", phase)
			paths[phase] = path
		}
	}
	require.Contains(t, paths, 1)
	require.Contains(t, paths, 2)
	for _, path := range paths {
		assert.NoFileExists(t, path, "each lane's valid request is consumed")
	}
}

func TestRunBlockRequestMalformedStopsWithPath(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	fake := &fakeHarness{}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask {
			return nil
		}
		path := blockPathFromPrompt(req.Prompt)
		return os.WriteFile(path, []byte(`{"question":`), 0o600)
	}

	stopped, output, err := startRun(t, dir, cfg, fake, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Nil(t, stopped.Blocker, "a malformed request does not become a saved blocker")
	assert.Contains(t, stopped.StopReason, "parse block request")
	assert.Contains(t, stopped.StopReason, "blockers")
}

// hostedHoldHarness is a fake harness whose agent lives in a pane a person can
// answer, so the lane holds a blocked turn instead of stopping.
type hostedHoldHarness struct {
	*fakeHarness
	mu       sync.Mutex
	unblocks int
}

func (h *hostedHoldHarness) Unblocked(context.Context) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.unblocks++
	return nil
}

// AnswerStarted reports that the pane is already taking the answer.
func (h *hostedHoldHarness) AnswerStarted(context.Context) error {
	return nil
}

// Answered runs the answer turn the way the same fake harness would.
func (h *hostedHoldHarness) Answered(ctx context.Context, req harness.Request) (harness.Result, error) {
	return h.Run(ctx, req)
}

func (h *hostedHoldHarness) unblockCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.unblocks
}

// TestRunHoldsHostedBlockAndContinues pins the run-level path: a hosted dialog
// hold keeps the run running, settles the same turn once, and continues to the
// gate and review instead of stopping.
func TestRunHoldsHostedBlockAndContinues(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Wait.Timeout = "1h"
	blocks := 0
	holder := &hostedHoldHarness{fakeHarness: &fakeHarness{
		agent: "worker-pane",
		block: func(req harness.Request) bool {
			if req.Step.Kind != orchestrate.StepTask || blocks > 0 {
				return false
			}
			blocks++
			return true
		},
	}}
	out := &syncBuffer{}
	run, err := orchestrate.Start(context.Background(), orchestrate.Options{
		ProjectDir: dir,
		Config:     cfg,
		Slug:       runSlug,
		Mode:       "careful",
		Harness: func(string, harness.Options) (harness.Adapter, error) {
			return holder, nil
		},
		Now:    func() time.Time { return fixedNow },
		Stdout: out,
		Stderr: out,
	})
	require.NoError(t, err, out.String())
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, holder.unblockCount(), "the lane waited once for the dialog")
	assert.Nil(t, run.Hold, "a cleared hold leaves no marker")
	assert.Empty(t, run.Pending)
	assert.Nil(t, run.Blocker)

	fake := holder.fakeHarness
	fake.mu.Lock()
	requests := append([]harness.Request(nil), fake.workerRequests...)
	fake.mu.Unlock()
	require.GreaterOrEqual(t, len(requests), 2, "the blocked task turn ran once and settled once")
	assert.False(t, requests[0].ResumePending)
	assert.True(t, requests[1].ResumePending, "the held turn settles instead of prompting twice")
	assert.Equal(t, requests[0].Step, requests[1].Step, "the same turn is settled, not the next one")
}

// TestRunDropsTheHoldWhileTheClearedTurnSettles pins that a cleared hold leaves
// the run record as soon as the agent works again. A settle that runs past the
// hold's deadline must not read as a stopped run or offer Resume.
func TestRunDropsTheHoldWhileTheClearedTurnSettles(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Wait.Timeout = "1h"
	settling := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	holder := &hostedHoldHarness{fakeHarness: &fakeHarness{
		agent:           "worker-pane",
		blockWorkerCall: 1,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepTask {
				return nil
			}
			once.Do(func() { close(settling) })
			<-release
			return nil
		},
	}}
	out := &syncBuffer{}
	done := make(chan error, 1)
	go func() {
		_, err := orchestrate.Start(context.Background(), orchestrate.Options{
			ProjectDir: dir,
			Config:     cfg,
			Slug:       runSlug,
			Mode:       "careful",
			Harness: func(string, harness.Options) (harness.Adapter, error) {
				return holder, nil
			},
			Now:    func() time.Time { return fixedNow },
			Stdout: out,
			Stderr: out,
		})
		done <- err
	}()
	<-settling

	// The cleared turn is still working. Its hold is gone, so a reading inside
	// the old deadline sees a working lane, and a reading past it is not expired.
	during := fixedNow.Add(30 * time.Minute)
	view, err := runview.LoadAt(cfg, dir, runSlug, "", during)
	require.NoError(t, err)
	assert.Nil(t, view.Hold, "the run record carries no live hold while the turn works")
	assert.False(t, view.Held(during), "a working agent is not waiting on a person")
	assert.False(t, view.HoldExpired(fixedNow.Add(2*time.Hour)),
		"the cleared turn's deadline cannot read as an expired hold")

	close(release)
	require.NoError(t, <-done, out.String())
}
