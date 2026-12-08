package orchestrate_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// reviewPrompt returns the reviewer request whose verdict file ends in suffix.
func reviewPrompt(f *fakeHarness, suffix string) harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, req := range f.reviewerRequests {
		if strings.HasSuffix(req.Step.Output, suffix) {
			return req
		}
	}
	return harness.Request{}
}

// reviewPromptContaining returns the first reviewer request whose verdict path
// contains marker.
func reviewPromptContaining(f *fakeHarness, marker string) harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, req := range f.reviewerRequests {
		if strings.Contains(req.Step.Output, marker) {
			return req
		}
	}
	return harness.Request{}
}

// lastReviewPrompt returns the last reviewer request whose verdict path
// contains marker. Integration rounds reuse one verdict path, so the newest
// request is the one that shows the current round's prompt.
func lastReviewPrompt(f *fakeHarness, marker string) harness.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var last harness.Request
	for _, req := range f.reviewerRequests {
		if strings.Contains(req.Step.Output, marker) {
			last = req
		}
	}
	return last
}

// TestRunTaskFollowUpRoundReadsFixDiff checks that a task review that rejects
// once gives round 2 the prior verdict file, its findings, and a fix packet that
// holds only what the fix changed, and that the next task starts clean.
func TestRunTaskFollowUpRoundReadsFixDiff(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runTwoTaskPhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceTask
	cfg.Implement.MaxRounds = 3
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.HasSuffix(path, "review-t1-a1-1.md") {
			return writeVerdict(path, "changes",
				"- [Correctness] work.txt:1 — the round is missing. Fix: write it.")
		}
		return writeVerdict(path, "approve", "")
	}
	taskTurns := 0
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
			return nil
		}
		taskTurns++
		if taskTurns > 1 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "first.txt"), []byte("first\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	second := reviewPrompt(fake, "review-t1-a2-1.md")
	require.NotEmpty(t, second.Prompt, "the task reviewed a second round")
	assert.Contains(t, second.Prompt, "## Follow-up round")
	assert.Contains(t, second.Prompt, "review-t1-a1-1.md", "round 2 names the previous verdict file")
	assert.Contains(t, second.Prompt, "the round is missing")
	assert.Contains(t, second.Prompt, "diffs/review-t1-a2-fix", "round 2 carries the fix packet")
	assert.Less(t, strings.Index(second.Prompt, "## Design"),
		strings.Index(second.Prompt, "## Follow-up round"),
		"the stable documents stay ahead of the follow-up block")
	assert.Less(t, strings.Index(second.Prompt, "## Verify"),
		strings.Index(second.Prompt, "## Follow-up round"),
		"the follow-up block comes after verify")
	assert.Less(t, strings.Index(second.Prompt, "## Follow-up round"),
		strings.Index(second.Prompt, "## Diff since"),
		"the follow-up block comes before the full diff")

	fixSource := readDesign(t, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "review-t1-a2-fix", "source.diff",
	))
	assert.Contains(t, fixSource, "work.txt", "the fix packet holds the file the fix changed")
	assert.NotContains(t, fixSource, "first.txt", "the fix packet leaves the reviewed tree's files out")

	third := reviewPromptContaining(fake, "review-t3-")
	require.NotEmpty(t, third.Prompt, "the next task reviewed its first round")
	assert.NotContains(t, third.Prompt, "## Follow-up round", "task 2 starts at round 1")
	assert.Nil(t, run.Review, "approval clears the saved review")
}

// TestRunPhaseFollowUpRoundReadsFixDiff checks the same follow-up shape for a
// phase review that rejects once.
func TestRunPhaseFollowUpRoundReadsFixDiff(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.MaxRounds = 3
	fake := &fakeHarness{}
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.HasSuffix(path, "review-p1-a1-1.md") {
			return writeVerdict(path, "changes",
				"- [Tests] work.txt:1 — no test covers the fix. Fix: add one.")
		}
		return writeVerdict(path, "approve", "")
	}
	taskTurns := 0
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind != orchestrate.StepTask || req.Step.Task != 1 {
			return nil
		}
		taskTurns++
		if taskTurns > 1 {
			return nil
		}
		return fsx.WriteFile(filepath.Join(req.Dir, "phase-first.txt"), []byte("first\n"))
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)

	second := reviewPrompt(fake, "review-p1-a2-1.md")
	require.NotEmpty(t, second.Prompt, "the phase reviewed a second round")
	assert.Contains(t, second.Prompt, "## Follow-up round")
	assert.Contains(t, second.Prompt, "review-p1-a1-1.md", "round 2 names the previous verdict file")
	assert.Contains(t, second.Prompt, "no test covers the fix")
	assert.Contains(t, second.Prompt, "diffs/review-p1-a2-fix", "round 2 carries the fix packet")

	fixSource := readDesign(t, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", run.ID, "diffs", "review-p1-a2-fix", "source.diff",
	))
	assert.Contains(t, fixSource, "work.txt", "the fix packet holds the file the fix changed")
	assert.NotContains(t, fixSource, "phase-first.txt", "the fix packet leaves the reviewed tree's files out")
	assert.Nil(t, run.Review, "approval clears the saved review")
}

// TestRunIntegrationReviewKeepsNoFollowUpHistory pins integration reviews as
// outside the task and phase follow-up lifecycle. A rejected integration round
// saves no review history, so the next round starts fresh and an approved
// integration leaves nothing behind for the next task or phase.
func TestRunIntegrationReviewKeepsNoFollowUpHistory(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.MaxRounds = 3
	cfg.Implement.Reviewers = []string{"fake@alpha"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.Verify = gateConfig(`test "$(ls lane-p*.txt 2>/dev/null | wc -l | tr -d ' ')" -le 1`)

	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error {
		if req.Step.Kind == orchestrate.StepIntegrate {
			err := os.Remove(filepath.Join(req.Dir, "lane-p1.txt"))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}
		return laneWork(req)
	}
	integrationReviews := 0
	fake.onReviewer = func(f *fakeHarness, path string) error {
		if strings.Contains(path, "review-t0-") {
			f.mu.Lock()
			integrationReviews++
			first := integrationReviews == 1
			f.mu.Unlock()
			if first {
				return writeVerdict(path, "changes",
					"- [Correctness] lane-p2.txt:1 — the combined tree drops a lane. Fix: keep it.")
			}
		}
		return writeVerdict(path, "approve", "")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.Equal(t, 2, integrationReviews, "the integration review ran two rounds")

	second := lastReviewPrompt(fake, "review-t0-")
	require.NotEmpty(t, second.Prompt, "the integration review ran a second round")
	assert.NotContains(t, second.Prompt, "## Follow-up round",
		"an integration round starts fresh instead of following up its last rejection")
	assert.NotContains(t, second.Prompt, "the combined tree drops a lane",
		"a fresh integration round does not repeat the prior findings")
	assert.Nil(t, run.Review, "an approved integration leaves no saved review behind")
}

// TestRunTaskFollowUpSurvivesClearedReviewerSession checks that a resume in a
// fresh reviewer session still receives the saved findings and fix diff, and
// that the cumulative round count continues instead of resetting.
func TestRunTaskFollowUpSurvivesClearedReviewerSession(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceTask
	cfg.Implement.MaxRounds = 1
	first := &fakeHarness{}
	first.onReviewer = func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes",
			"- [Correctness] work.txt:1 — the round is missing. Fix: write it.")
	}

	stopped, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped)
	require.NotNil(t, stopped.Review, "the rejected review is saved")
	assert.Equal(t, 1, stopped.Review.Rounds)
	require.Len(t, stopped.Review.Findings, 1)
	assert.Contains(t, stopped.Review.Verdicts, filepath.Join(
		runWorktree(t, dir), ".good-vibes", "runs", stopped.ID, "review-t1-a1-1.md",
	))

	store := orchestrate.NewStore(dir)
	saved, loadErr := store.Load(stopped.ID)
	require.NoError(t, loadErr)
	require.NotNil(t, saved.Review, "the saved state keeps the rejected review")
	require.Equal(t, 1, saved.Review.Rounds)
	cleared := 0
	for key := range saved.Sessions {
		if strings.HasPrefix(key, "reviewer") {
			delete(saved.Sessions, key)
			cleared++
		}
	}
	require.Positive(t, cleared, "the rejected round saved a reviewer session to clear")
	require.NoError(t, store.Save(saved))

	resumed := &fakeHarness{}
	var roundsBeforeReview int
	resumed.onReviewer = func(_ *fakeHarness, path string) error {
		if strings.HasSuffix(path, "review-t1-a2-1.md") {
			current, readErr := store.Load(stopped.ID)
			require.NoError(t, readErr)
			roundsBeforeReview = current.Review.Rounds
		}
		return writeVerdict(path, "approve", "")
	}

	run, resumedOutput, err := resumeRun(t, dir, cfg, resumed, stopped.ID)
	require.NoError(t, err, resumedOutput)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, roundsBeforeReview, "the cumulative count continues from the saved round")

	second := reviewPrompt(resumed, "review-t1-a2-1.md")
	require.NotEmpty(t, second.Prompt, "the resumed run reviewed a second round")
	assert.Contains(t, second.Prompt, "## Follow-up round")
	assert.Contains(t, second.Prompt, "review-t1-a1-1.md", "the fresh session names the prior verdict file")
	assert.Contains(t, second.Prompt, "the round is missing")
	assert.Contains(t, second.Prompt, "diffs/review-t1-a2-fix")
	assert.Contains(t, second.Prompt, "## Design", "a cleared session gets the full documents again")
}
