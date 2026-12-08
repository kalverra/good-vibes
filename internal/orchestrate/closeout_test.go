package orchestrate_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// closeoutRequests returns the close-out turns the fake served.
func closeoutRequests(f *fakeHarness) []harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []harness.Request
	for _, req := range f.workerRequests {
		if req.Step.Kind == orchestrate.StepCloseout {
			found = append(found, req)
		}
	}
	return found
}

func TestRunWritesCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	cfg.Implement.Closeout.Worker = "fake@closeout-model"
	fake := &fakeHarness{usage: &harness.Usage{
		InputTokens: 10, OutputTokens: 5, HasCost: true, CostUSD: 0.01,
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NotContains(t, output, "kept only closeout.md",
		"writing the close-out alone is not a guarded edit")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	assert.Equal(t, "fake", run.Closeout.Worker.Harness)
	assert.Equal(t, "closeout-model", run.Closeout.Worker.Model, "a named worker is saved")
	assert.Equal(t, 10, run.Closeout.Usage.InputTokens, "the turn's spend is saved")
	assert.InDelta(t, 0.01, run.Closeout.Usage.CostUSD, 0.0001)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, change.CloseoutGuide)
	assert.Contains(t, turns[0].Prompt, "Do not run `good-vibes done`.")
	assert.NotContains(t, turns[0].Prompt, "Run `good-vibes done")
	assert.Contains(t, turns[0].Prompt, "changes/rate-limit-api/closeout.md")
	assert.NotContains(t, turns[0].Prompt, "---\ndraft: true\n---")

	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.NotContains(t, body, "draft: true")
	assert.Contains(t, body, "# Close-out")
	for _, section := range docshape.CloseoutSections() {
		assert.Contains(t, body, "## "+section)
	}

	// The close-out lands in the last checkpoint, so it lands with the branch.
	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	tree := gitOutput(t, runWorktree(t, dir), "ls-tree", "-r", "--name-only", last.Tree)
	assert.Contains(t, tree, "changes/rate-limit-api/"+change.CloseoutFile)

	// The close-out's spend belongs to the run alone: not to a phase or a task.
	phase := run.Usage(orchestrate.PhaseScope(1))
	task := run.Usage(orchestrate.TaskScope(1))
	total := run.Usage(orchestrate.RunScope())
	assert.Equal(t, 10, task.InputTokens, "the task checkpoint keeps its own turn")
	assert.Equal(t, phase.InputTokens+run.Closeout.Usage.InputTokens, total.InputTokens,
		"the run total adds the close-out turn on top of the phase")
	assert.Positive(t, run.Closeout.Usage.InputTokens)

	summary := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "- Close-out: written")
	assert.Contains(t, summary, "| closeout-model | 15 | $0.01 |",
		"the summary's per-model table carries the close-out turn")
}

func TestRunCloseoutDisabledWritesNoState(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = false
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Closeout)
	assert.Empty(t, closeoutRequests(fake))
	_, err = os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestRunCloseoutGuardKeepsOnlyTheCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	fake := &fakeHarness{
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			return fsx.WriteFile(filepath.Join(req.Dir, "sneaky.txt"), []byte("not allowed\n"))
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Contains(t, output, "the turn changed other files; kept only closeout.md")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	_, err = os.Stat(filepath.Join(runWorktree(t, dir), "sneaky.txt"))
	require.ErrorIs(t, err, os.ErrNotExist, "the guard undoes an edit outside closeout.md")
	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.Contains(t, body, "## Consequences")
}

func TestRunCloseoutWorkerInheritsFinalGate(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Final.Verify = gateConfig("true")
	cfg.Implement.Final.Worker = "fake@final-worker"
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.NotNil(t, run.Final)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, "final-worker", run.Closeout.Worker.Model,
		"an empty closeout worker uses the final gate's worker")
}

func TestRunCloseoutKeepsExistingCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	path := filepath.Join(dir, "changes", runSlug, change.CloseoutFile)
	existing := "---\nslug: rate-limit-api\n---\n\n# Close-out\n\n## Consequences\n\nAlready written.\n"
	require.NoError(t, os.WriteFile(path, []byte(existing), 0o600))
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	assert.Empty(t, closeoutRequests(fake), "a pre-existing close-out starts no turn")
	assert.Equal(t, existing, readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile)))
}

// readFile reads a test file.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

// TestRunCloseoutTurnErrorFailsSoft checks that a close-out turn that errors
// leaves the run done, with the reason saved and its spend counted.
func TestRunCloseoutTurnErrorFailsSoft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{
		usage: &harness.Usage{InputTokens: 10, OutputTokens: 5, HasCost: true, CostUSD: 0.01},
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			return errors.New("the model gave up")
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status, "a bad close-out never fails the run")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, "the model gave up")
	assert.Len(t, closeoutRequests(fake), 1, "a turn error gets no repair turn")
	assert.Positive(t, run.Closeout.Usage.InputTokens, "the failed turn's spend is saved")
	assert.Positive(t, run.Usage(orchestrate.RunScope()).InputTokens)
	_, statErr := os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	require.ErrorIs(t, statErr, os.ErrNotExist, "a failed turn leaves no close-out behind")

	summary := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "- Close-out: not written (the close-out turn failed:")
}

// TestRunCloseoutMissingFileFailsSoft checks that a turn that writes nothing
// fails the close-out instead of the run, the same as a turn error.
func TestRunCloseoutMissingFileFailsSoft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{skipCloseoutWrite: true}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, "wrote no closeout.md")
	assert.Len(t, closeoutRequests(fake), 1,
		"a file that is never written fails like a turn error, with no repair turn")
}

// TestRunCloseoutRepairsOnce checks that an invalid close-out gets exactly one
// repair turn in the same session, and that a fixed close-out is kept.
func TestRunCloseoutRepairsOnce(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	fake := &fakeHarness{
		skipCloseoutWrite: true,
		onWorker: func(f *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			if len(closeoutRequests(f)) == 1 {
				body := "# Close-out\n\n## Consequences\n\nHalf written.\n"
				return fsx.WriteFile(
					filepath.Join(req.Dir, "changes", runSlug, change.CloseoutFile),
					[]byte(body),
				)
			}
			return writeCloseout(req.Dir)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 2)
	assert.Contains(t, turns[1].Prompt, "is not ready")
	assert.Contains(t, turns[1].Prompt, `missing "## Alternatives considered"`)
	assert.NotContains(t, turns[1].Prompt, "draft: true")
	assert.Equal(t, "worker-session", turns[1].Session, "the repair turn continues the same session")

	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	for _, section := range docshape.CloseoutSections() {
		assert.Contains(t, body, "## "+section)
	}
}

// TestRunCloseoutRepairsMissingOverviewMermaid checks that an Overview section
// without a mermaid fence triggers a repair turn with the specific message.
func TestRunCloseoutRepairsMissingOverviewMermaid(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	fake := &fakeHarness{
		skipCloseoutWrite: true,
		onWorker: func(f *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			if len(closeoutRequests(f)) == 1 {
				body := "# Close-out\n\n## Overview\n\nPlain text.\n\n" +
					"## Consequences\n\nNone.\n\n## Alternatives considered\n\nNone.\n\n" +
					"## Implementation notes\n\nNone.\n\n## Follow-ups\n\nNone.\n"
				return fsx.WriteFile(
					filepath.Join(req.Dir, "changes", runSlug, change.CloseoutFile),
					[]byte(body),
				)
			}
			return writeCloseout(req.Dir)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 2)
	assert.Contains(t, turns[1].Prompt, `"## Overview" must include a mermaid diagram visualizing the overall changes`)
}

// TestRunCloseoutInvalidTwiceFailsSoft checks that the repair turn gets no
// second chance.
func TestRunCloseoutInvalidTwiceFailsSoft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{
		skipCloseoutWrite: true,
		onWorker: func(_ *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			return fsx.WriteFile(
				filepath.Join(req.Dir, "changes", runSlug, change.CloseoutFile),
				[]byte("# Close-out\n\n## Consequences\n\nStill wrong.\n"),
			)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, `missing "## Alternatives considered"`)
	assert.Len(t, closeoutRequests(fake), 2, "one repair turn and no more")
	_, statErr := os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	require.ErrorIs(t, statErr, os.ErrNotExist, "a failed close-out is dropped, not left behind")
}

// TestRunCloseoutFailedRepairLeavesTheTreeClean checks that a repair turn that
// fails drops the first turn's partial close-out and any stray file, so a
// failed close-out leaves the tree as it started.
func TestRunCloseoutFailedRepairLeavesTheTreeClean(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	fake := &fakeHarness{
		skipCloseoutWrite: true,
		onWorker: func(f *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			if len(closeoutRequests(f)) == 1 {
				body := "# Close-out\n\n## Consequences\n\nHalf written.\n"
				require.NoError(t, fsx.WriteFile(
					filepath.Join(req.Dir, "changes", runSlug, change.CloseoutFile),
					[]byte(body),
				))
				return fsx.WriteFile(filepath.Join(req.Dir, "stray.txt"), []byte("stray\n"))
			}
			return errors.New("the model gave up")
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, "the model gave up")
	assert.Len(t, closeoutRequests(fake), 2, "one repair turn ran")
	_, statErr := os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	require.ErrorIs(t, statErr, os.ErrNotExist, "the first turn's partial close-out is dropped")
	_, statErr = os.Stat(filepath.Join(runWorktree(t, dir), "stray.txt"))
	require.ErrorIs(t, statErr, os.ErrNotExist, "a stray file is kept out")
}

// TestRunCloseoutBlockedTurnResumesTheSameTurn checks that a hosted turn that
// waits on a person stops the run, saves its spend, and resumes without a
// second prompt.
func TestRunCloseoutBlockedTurnResumesTheSameTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	require.NoError(t, fsx.WriteFile(
		filepath.Join(dir, "custom-closeout.md"),
		[]byte("Custom closeout for {{.Slug}}.\n"),
	))
	cfg.Implement.Prompts.Closeout = "custom-closeout.md"
	blocking := &fakeHarness{
		blockWorkerCall: 2,
		usage:           &harness.Usage{InputTokens: 7, OutputTokens: 3, HasCost: true, CostUSD: 0.02},
		onBlock: func(req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			return writeBlockRequest(req, "Is the close-out summary complete?", "Confirm and resume.")
		},
	}

	stopped, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.Equal(t, orchestrate.Stopped, stopped.Status)
	require.NotNil(t, stopped.Closeout)
	assert.Equal(t, closing.CloseoutPending, stopped.Closeout.Status)
	assert.Equal(t, "worker", stopped.Pending)
	require.NotNil(t, stopped.Blocker)
	assert.Equal(t, "Is the close-out summary complete?", stopped.Blocker.Question)
	assert.Equal(t, "Confirm and resume.", stopped.Blocker.Remedy)
	assert.Equal(t, 7, stopped.Closeout.Usage.InputTokens, "the blocked turn's spend reaches the rollup")
	blockedTurns := closeoutRequests(blocking)
	require.Len(t, blockedTurns, 1)
	assert.Contains(t, blockedTurns[0].Prompt, "Custom closeout for rate-limit-api.",
		"a custom template still runs")
	assert.True(t, promptEndsWithBlockSection(blockedTurns[0].Prompt),
		"the blocker guidance follows a custom template")

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	assert.Equal(t, 7, run.Closeout.Usage.InputTokens, "the resume keeps the stopped turn's spend")
	assert.Empty(t, run.Pending)
	assert.Nil(t, run.Blocker, "a successful close-out clears the blocker")

	turns := closeoutRequests(resumed)
	require.Len(t, turns, 1)
	assert.True(t, turns[0].ResumePending, "the resume settles the blocked turn instead of prompting again")
}

// TestRunCloseoutResumeSkipsAWrittenCloseout checks that a run that already
// wrote a close-out never writes a second one.
func TestRunCloseoutResumeSkipsAWrittenCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	written, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.NotNil(t, written.Closeout)
	require.Equal(t, closing.CloseoutWritten, written.Closeout.Status)
	stopAfterCloseout(t, dir, written)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, closing.CloseoutWritten, run.Closeout.Status)
	assert.Empty(t, closeoutRequests(resumed), "a written close-out is never rewritten")
}

// TestRunCloseoutResumeSkipsAFailedCloseout checks that a failed close-out is
// kept instead of retried forever.
func TestRunCloseoutResumeSkipsAFailedCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	failing := &fakeHarness{onWorker: func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepCloseout {
			return nil
		}
		return errors.New("the model gave up")
	}}
	failed, output, err := startRun(t, dir, cfg, failing, false)
	require.NoError(t, err, output)
	require.NotNil(t, failed.Closeout)
	require.Equal(t, closing.CloseoutFailed, failed.Closeout.Status)
	stopAfterCloseout(t, dir, failed)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, closing.CloseoutFailed, run.Closeout.Status, "the saved reason stays")
	assert.Empty(t, closeoutRequests(resumed), "a failed close-out does not retry forever")
}

// TestRunResumeWithoutCloseoutStateDoesNotWrite checks that a run saved before
// the field existed resumes unchanged.
func TestRunResumeWithoutCloseoutStateDoesNotWrite(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	run.Closeout = nil
	stopAfterCloseout(t, dir, run)

	resumed := &fakeHarness{}
	again, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, again.Status)
	assert.Nil(t, again.Closeout)
	assert.Empty(t, closeoutRequests(resumed))
}

// stopAfterCloseout marks a finished run stopped, the way a crash between the
// close-out and finish leaves it, so a resume can continue it.
func stopAfterCloseout(t *testing.T, dir string, run *orchestrate.Run) {
	t.Helper()
	run.Status = orchestrate.Stopped
	run.StopReason = "test stop"
	require.NoError(t, orchestrate.NewStore(dir).Save(run))
}

// TestCloseoutPromptListsTaskAndPhaseFollowUps checks that a close-out names a
// finding a phase review deferred, even when the final gate deferred none.
func TestCloseoutPromptListsTaskAndPhaseFollowUps(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.AutoClose = false
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"fake"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.BlockingAfter = 0
	cfg.Implement.LateBlocking = []string{"Correctness", "Docs"}
	finding := "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it."
	fake := &fakeHarness{onReviewer: func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes", finding)
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.FollowUps, 1, "the phase review deferred its late finding")
	assert.Nil(t, run.Review, "the deferred approval clears the review")

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, "Follow-ups the reviews deferred")
	assert.Contains(t, turns[0].Prompt, "name the constant")

	summary := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(
		t,
		summary,
		"- Follow-ups:\n  - [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.\n",
		"the summary lists the phase follow-up without a final-gate follow-up",
	)
}

// TestCloseoutPromptNamesEveryPhase checks that the close-out prompt carries
// each handoff the run wrote.
func TestCloseoutPromptNamesEveryPhase(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{}
	_, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, "### Phase 1: Storage")
	assert.Contains(t, turns[0].Prompt, "### Phase 2: API")
	assert.Contains(t, turns[0].Prompt, "**Follow-ups**")
}
