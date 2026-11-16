package orchestrate_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func readWorktreeDesign(t *testing.T, run *orchestrate.Run) string {
	t.Helper()
	path := filepath.Join(run.Worktree, "changes", runSlug, change.DesignFile)
	data, err := os.ReadFile(path) //nolint:gosec // test fixture path
	require.NoError(t, err)
	return string(data)
}

func readCheckpointDesign(t *testing.T, dir string, cp orchestrate.Checkpoint) string {
	t.Helper()
	return gitOutput(t, dir, "show", cp.Commit+":changes/"+runSlug+"/"+change.DesignFile)
}

func TestRunPhaseCadenceReviewCheckboxes(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"fake@alpha", "fake@beta"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.MaxRounds = 2

	fake := &fakeHarness{}
	phaseFixSawReset := false
	phaseFixAttemptedTick := false
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepPhaseFix {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, change.DesignFile)
		body, err := os.ReadFile(designPath) //nolint:gosec // test fixture path
		if err != nil {
			return err
		}
		reviews, err := change.ParseReviews(string(body))
		if err != nil {
			return err
		}
		done, total := reviews.Counts()
		if total == 2 && done == 0 {
			phaseFixSawReset = true
		}
		// Worker attempts to tick a ## Reviews checkbox; afterTurn must revert it.
		ticked, _, err := change.SetReviewerDone(string(body), change.PhaseReviewScope(1), "fake@alpha", true)
		if err != nil {
			return err
		}
		phaseFixAttemptedTick = true
		return fsx.WriteFile(designPath, []byte(ticked))
	}

	round1BetaRejected := false
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "review-p1-") {
			return nil
		}
		// Reviewer 2 (fake@beta) rejects on round 1, approves on round 2.
		if strings.HasSuffix(path, "-2.md") && !round1BetaRejected {
			round1BetaRejected = true
			return writeVerdict(path, "changes", "- fix phase 1")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, phaseFixAttemptedTick)
	assert.True(t, phaseFixSawReset, "fix round must reset all Phase 1 review checkboxes to [ ]")
	assert.Contains(t, output, "reset 1 checkbox(es) the worker ticked")

	designBody := readWorktreeDesign(t, run)
	reviews, err := change.ParseReviews(designBody)
	require.NoError(t, err)
	done, total := reviews.Counts()
	assert.Equal(t, 2, total)
	assert.Equal(t, 2, done)
	assert.Contains(t, designBody, "- [x] Phase 1 review: fake@alpha")
	assert.Contains(t, designBody, "- [x] Phase 1 review: fake@beta")

	// Last checkpoint (phase handoff) must carry the ticked design.md.
	require.NotEmpty(t, run.Checkpoints)
	cpBody := readCheckpointDesign(t, dir, run.Checkpoints[len(run.Checkpoints)-1])
	assert.Contains(t, cpBody, "- [x] Phase 1 review: fake@alpha")
	assert.Contains(t, cpBody, "- [x] Phase 1 review: fake@beta")

	// Worker and reviewer prompts strip ## Reviews alongside ## TODO.
	fake.mu.Lock()
	defer fake.mu.Unlock()
	for _, req := range fake.workerRequests {
		assert.NotContains(t, req.Prompt, "## Reviews")
	}
	for _, req := range fake.reviewerRequests {
		if designSec, ok := markdown.Section(req.Prompt, "Design"); ok {
			assert.NotContains(t, designSec, "## Reviews")
		}
	}
}

func TestRunPhaseCadenceMaxRoundsLeavesOpenReviewCheckbox(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"fake@alpha", "fake@beta"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.MaxRounds = 1

	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.HasSuffix(path, "-2.md") {
			return writeVerdict(path, "changes", "- still broken")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.Error(t, err, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)

	designBody := readWorktreeDesign(t, run)
	assert.Contains(t, designBody, "- [x] Phase 1 review: fake@alpha")
	assert.Contains(t, designBody, "- [ ] Phase 1 review: fake@beta")
}

func TestRunFinalGateReviewCheckboxesAndCheckpointFold(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha", "fake@beta"}
	cfg.Implement.MaxRounds = 2

	fake := &fakeHarness{}
	finalFixSawReset := false
	finalFixAttemptedTick := false
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepFinalFix {
			return nil
		}
		designPath := filepath.Join(req.Dir, "changes", runSlug, change.DesignFile)
		body, err := os.ReadFile(designPath) //nolint:gosec // test fixture path
		if err != nil {
			return err
		}
		reviews, err := change.ParseReviews(string(body))
		if err != nil {
			return err
		}
		done, total := reviews.Counts()
		if total == 2 && done == 0 {
			finalFixSawReset = true
		}
		// Final worker attempts to tick a ## Reviews checkbox; afterTurn must revert it.
		ticked, _, err := change.SetReviewerDone(string(body), change.FinalReviewScope, "fake@alpha", true)
		if err != nil {
			return err
		}
		finalFixAttemptedTick = true
		return fsx.WriteFile(designPath, []byte(ticked))
	}

	round1BetaRejected := false
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		if strings.HasSuffix(path, "-2.md") && !round1BetaRejected {
			round1BetaRejected = true
			return writeVerdict(path, "changes", "- fix final issue")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)
	assert.True(t, finalFixAttemptedTick)
	assert.True(t, finalFixSawReset, "final fix round must reset Final review checkboxes to [ ]")
	assert.Contains(t, output, "reset 1 checkbox(es) the worker ticked")

	designBody := readWorktreeDesign(t, run)
	assert.Contains(t, designBody, "- [x] Final review: fake@alpha")
	assert.Contains(t, designBody, "- [x] Final review: fake@beta")

	// Final checkpoint must carry the ticked design.md.
	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.True(t, last.Final)
	cpBody := readCheckpointDesign(t, dir, last)
	assert.Contains(t, cpBody, "- [x] Final review: fake@alpha")
	assert.Contains(t, cpBody, "- [x] Final review: fake@beta")

	fake.mu.Lock()
	defer fake.mu.Unlock()
	for _, req := range fake.workerRequests {
		assert.NotContains(t, req.Prompt, "## Reviews")
	}
	for _, req := range fake.reviewerRequests {
		if designSec, ok := markdown.Section(req.Prompt, "Design"); ok {
			assert.NotContains(t, designSec, "## Reviews")
		}
	}
}

func TestRunFinalGateFirstRoundApprovalFoldsTickedDesignIntoCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha"}

	fake := &fakeHarness{}
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Equal(t, orchestrate.Done, run.Status)

	require.NotEmpty(t, run.Checkpoints)
	last := run.Checkpoints[len(run.Checkpoints)-1]
	cpBody := readCheckpointDesign(t, dir, last)
	assert.Contains(t, cpBody, "- [x] Final review: fake@alpha")
}

func TestRunFinalGateMaxRoundsLeavesOpenReviewCheckbox(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha"}
	cfg.Implement.MaxRounds = 1

	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.Contains(path, "final-review-") {
			return writeVerdict(path, "changes", "- still broken")
		}
		return nil
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.Error(t, err, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)

	designBody := readWorktreeDesign(t, run)
	assert.Contains(t, designBody, "- [ ] Final review: fake@alpha")
}

func TestRunReviewerCannotModifyReviewsSection(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha"}

	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if !strings.Contains(path, "final-review-") {
			return nil
		}
		// Navigate from <worktree>/.good-vibes/runs/<runID>/<verdict> to worktree root.
		worktreeDir := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(path))))
		designPath := filepath.Join(worktreeDir, "changes", runSlug, change.DesignFile)
		body, err := os.ReadFile(designPath) //nolint:gosec // test fixture path
		if err != nil {
			return err
		}
		ticked, _, err := change.SetReviewerDone(string(body), change.FinalReviewScope, "fake@alpha", true)
		if err != nil {
			return err
		}
		return fsx.WriteFile(designPath, []byte(ticked))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.Error(t, err, output)
	assert.Equal(t, orchestrate.Stopped, run.Status)
	assert.Contains(t, run.StopReason, "a reviewer changed the worktree; its changes were reset")

	designBody := readWorktreeDesign(t, run)
	assert.Contains(t, designBody, "- [ ] Final review: fake@alpha")
}
