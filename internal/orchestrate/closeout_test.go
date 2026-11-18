package orchestrate_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// closeoutRequests returns the draft close-out turns the fake served.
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

func TestRunDraftsCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	cfg.Implement.Closeout.Worker = "fake@draft-model"
	fake := &fakeHarness{usage: &harness.Usage{
		InputTokens: 10, OutputTokens: 5, HasCost: true, CostUSD: 0.01,
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.NotContains(t, output, "the close-out draft changed other files",
		"writing the draft alone is not a guarded edit")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Equal(t, "fake", run.Closeout.Worker.Harness)
	assert.Equal(t, "draft-model", run.Closeout.Worker.Model, "a named worker is saved")
	assert.Equal(t, 10, run.Closeout.Usage.InputTokens, "the turn's spend is saved")
	assert.InDelta(t, 0.01, run.Closeout.Usage.CostUSD, 0.0001)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 1)
	assert.Contains(t, turns[0].Prompt, change.CloseoutGuide)
	assert.Contains(t, turns[0].Prompt, "changes/rate-limit-api/closeout.md")
	assert.Contains(t, turns[0].Prompt, "---\ndraft: true\n---")

	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	assert.True(t, change.CloseoutIsDraft([]byte(body)), "the draft carries the marker")
	assert.Contains(t, body, "# Close-out")
	for _, section := range change.CloseoutSections {
		assert.Contains(t, body, "## "+section)
	}

	// The draft lands in the last checkpoint, so it lands with the branch.
	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	tree := gitOutput(t, runWorktree(t, dir), "ls-tree", "-r", "--name-only", last.Tree)
	assert.Contains(t, tree, "changes/rate-limit-api/"+change.CloseoutFile)

	// The draft's spend belongs to the run alone: not to a phase or a task.
	phase := run.Usage(orchestrate.PhaseScope(1))
	task := run.Usage(orchestrate.TaskScope(1))
	total := run.Usage(orchestrate.RunScope())
	assert.Equal(t, 10, task.InputTokens, "the task checkpoint keeps its own turn")
	assert.Equal(t, phase.InputTokens+run.Closeout.Usage.InputTokens, total.InputTokens,
		"the run total adds the draft turn on top of the phase")
	assert.Positive(t, run.Closeout.Usage.InputTokens)

	summary := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "- Close-out: drafted")
	assert.Contains(t, summary, "| draft-model | 15 | $0.01 |",
		"the summary's per-model table carries the draft turn")
}

func TestRunCloseoutDraftOffWritesNoState(t *testing.T) {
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

func TestRunCloseoutGuardKeepsOnlyTheDraft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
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
	assert.Contains(t, output, "the close-out draft changed other files")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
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

func TestRunCloseoutKeepsAPersonsCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	path := filepath.Join(dir, "changes", runSlug, change.CloseoutFile)
	person := "---\nslug: rate-limit-api\n---\n\n# Close-out\n\n## Consequences\n\nA person wrote this.\n"
	require.NoError(t, os.WriteFile(path, []byte(person), 0o600))
	fake := &fakeHarness{}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Empty(t, closeoutRequests(fake), "a person's close-out starts no turn")
	assert.Equal(t, person, readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile)))
}

// readFile reads a test file.
func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path) //nolint:gosec // test temp dir
	require.NoError(t, err)
	return string(content)
}

// TestCloseoutLine checks the one line the summary and status print.
func TestCloseoutLine(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		run  *orchestrate.Run
		want string
	}{
		{name: "nil run", run: nil, want: ""},
		{name: "no draft state", run: &orchestrate.Run{}, want: ""},
		{
			name: "pending",
			run:  &orchestrate.Run{Closeout: &orchestrate.CloseoutState{Status: orchestrate.CloseoutPending}},
			want: "pending",
		},
		{
			name: "drafted",
			run:  &orchestrate.Run{Closeout: &orchestrate.CloseoutState{Status: orchestrate.CloseoutDrafted}},
			want: "drafted",
		},
		{
			name: "failed with a reason",
			run: &orchestrate.Run{Closeout: &orchestrate.CloseoutState{
				Status: orchestrate.CloseoutFailed,
				Reason: "the draft turn timed out",
			}},
			want: "not drafted (the draft turn timed out)",
		},
		{
			name: "failed without a reason",
			run:  &orchestrate.Run{Closeout: &orchestrate.CloseoutState{Status: orchestrate.CloseoutFailed}},
			want: "not drafted",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, orchestrate.CloseoutLine(tt.run))
		})
	}
}

// TestRunCloseoutTurnErrorFailsSoft checks that a draft turn that errors leaves
// the run done, with the reason saved and its spend counted.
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
	assert.Equal(t, orchestrate.Done, run.Status, "a bad draft never fails the run")
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, "the model gave up")
	assert.Len(t, closeoutRequests(fake), 1, "a turn error gets no repair turn")
	assert.Positive(t, run.Closeout.Usage.InputTokens, "the failed turn's spend is saved")
	assert.Positive(t, run.Usage(orchestrate.RunScope()).InputTokens)
	_, statErr := os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	require.ErrorIs(t, statErr, os.ErrNotExist, "a failed turn leaves no draft behind")

	summary := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.SummaryFile))
	assert.Contains(t, summary, "- Close-out: not drafted (the draft turn failed:")
}

// TestRunCloseoutMissingFileFailsSoft checks that a turn that writes nothing
// fails the draft instead of the run, the same as a turn error.
func TestRunCloseoutMissingFileFailsSoft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{skipCloseoutWrite: true}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, "wrote no closeout.md")
	assert.Len(t, closeoutRequests(fake), 1,
		"a file that is never written fails like a turn error, with no repair turn")
}

// TestRunCloseoutRepairsOnce checks that an invalid draft gets exactly one
// repair turn in the same session, and that a fixed draft is kept.
func TestRunCloseoutRepairsOnce(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	fake := &fakeHarness{
		skipCloseoutWrite: true,
		onWorker: func(f *fakeHarness, req harness.Request) error {
			if req.Step.Kind != orchestrate.StepCloseout {
				return nil
			}
			if len(closeoutRequests(f)) == 1 {
				body := "---\ndraft: true\n---\n\n# Close-out\n\n## Consequences\n\nHalf written.\n"
				return fsx.WriteFile(
					filepath.Join(req.Dir, "changes", runSlug, change.CloseoutFile),
					[]byte(body),
				)
			}
			return writeCloseoutDraft(req.Dir)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)

	turns := closeoutRequests(fake)
	require.Len(t, turns, 2)
	assert.Contains(t, turns[1].Prompt, "is not ready")
	assert.Contains(t, turns[1].Prompt, `missing "## Alternatives considered"`)
	assert.Equal(t, "worker-session", turns[1].Session, "the repair turn continues the same session")

	body := readFile(t, filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	for _, section := range change.CloseoutSections {
		assert.Contains(t, body, "## "+section)
	}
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
				[]byte("---\ndraft: true\n---\n\n# Close-out\n\n## Consequences\n\nStill wrong.\n"),
			)
		},
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutFailed, run.Closeout.Status)
	assert.Contains(t, run.Closeout.Reason, `missing "## Alternatives considered"`)
	assert.Len(t, closeoutRequests(fake), 2, "one repair turn and no more")
	_, statErr := os.Stat(filepath.Join(runWorktree(t, dir), "changes", runSlug, change.CloseoutFile))
	require.ErrorIs(t, statErr, os.ErrNotExist, "a failed draft is dropped, not left behind")
}

// TestRunCloseoutBlockedTurnResumesTheSameTurn checks that a hosted turn that
// waits on a person stops the run, saves its spend, and resumes without a
// second prompt.
func TestRunCloseoutBlockedTurnResumesTheSameTurn(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	blocking := &fakeHarness{
		blockWorkerCall: 2,
		usage:           &harness.Usage{InputTokens: 7, OutputTokens: 3, HasCost: true, CostUSD: 0.02},
	}

	stopped, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.Equal(t, orchestrate.Stopped, stopped.Status)
	require.NotNil(t, stopped.Closeout)
	assert.Equal(t, orchestrate.CloseoutPending, stopped.Closeout.Status)
	assert.Equal(t, "worker", stopped.Pending)
	assert.Equal(t, 7, stopped.Closeout.Usage.InputTokens, "the blocked turn's spend reaches the rollup")

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Closeout)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Equal(t, 7, run.Closeout.Usage.InputTokens, "the resume keeps the stopped turn's spend")

	turns := closeoutRequests(resumed)
	require.Len(t, turns, 1)
	assert.True(t, turns[0].ResumePending, "the resume settles the blocked turn instead of prompting again")
}

// TestRunCloseoutResumeSkipsADraftedCloseout checks that a run that already
// drafted never writes a second one.
func TestRunCloseoutResumeSkipsADraftedCloseout(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	drafted, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	require.NotNil(t, drafted.Closeout)
	require.Equal(t, orchestrate.CloseoutDrafted, drafted.Closeout.Status)
	stopAfterDraft(t, dir, drafted)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, orchestrate.CloseoutDrafted, run.Closeout.Status)
	assert.Empty(t, closeoutRequests(resumed), "a drafted close-out is never rewritten")
}

// TestRunCloseoutResumeSkipsAFailedDraft checks that a failed draft is kept
// instead of retried forever.
func TestRunCloseoutResumeSkipsAFailedDraft(t *testing.T) {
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
	require.Equal(t, orchestrate.CloseoutFailed, failed.Closeout.Status)
	stopAfterDraft(t, dir, failed)

	resumed := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, orchestrate.CloseoutFailed, run.Closeout.Status, "the saved reason stays")
	assert.Empty(t, closeoutRequests(resumed), "a failed draft does not retry forever")
}

// TestRunResumeWithoutCloseoutStateDoesNotDraft checks that a run saved before
// the field existed resumes unchanged.
func TestRunResumeWithoutCloseoutStateDoesNotDraft(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.Closeout.Enabled = true
	run, output, err := startRun(t, dir, cfg, &fakeHarness{}, false)
	require.NoError(t, err, output)
	run.Closeout = nil
	stopAfterDraft(t, dir, run)

	resumed := &fakeHarness{}
	again, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, again.Status)
	assert.Nil(t, again.Closeout)
	assert.Empty(t, closeoutRequests(resumed))
}

// stopAfterDraft marks a finished run stopped, the way a crash between the
// draft and finish leaves it, so a resume can continue it.
func stopAfterDraft(t *testing.T, dir string, run *orchestrate.Run) {
	t.Helper()
	run.Status = orchestrate.Stopped
	run.StopReason = "test stop"
	require.NoError(t, orchestrate.NewStore(dir).Save(run))
}

// TestCloseoutPromptNamesEveryPhase checks that the draft prompt carries each
// handoff the run wrote.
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
