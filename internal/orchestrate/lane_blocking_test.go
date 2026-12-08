package orchestrate_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// TestRunPhaseLateFindingsBecomeFollowUps checks that a phase review round past
// blocking_after defers a non-late finding, approves, ticks the reviewer's
// checkbox, and clears the saved review.
func TestRunPhaseLateFindingsBecomeFollowUps(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"fake@alpha"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.MaxRounds = 4
	cfg.Implement.BlockingAfter = 2
	cfg.Implement.LateBlocking = []string{"Correctness", "Docs"}
	findings := map[string]string{
		"review-p1-a1-1.md": "- [Tests] work.txt:1 — no test covers the fix. Fix: add one.",
		"review-p1-a2-1.md": "- [Architecture/Design] work.txt:1 — split the seam. Fix: move it.",
		"review-p1-a3-1.md": "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it.",
	}
	fake := &fakeHarness{onReviewer: func(_ *fakeHarness, path string) error {
		for suffix, finding := range findings {
			if strings.HasSuffix(path, suffix) {
				return writeVerdict(path, "changes", finding)
			}
		}
		return writeVerdict(path, "approve", "")
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Nil(t, run.Review, "deferred approval clears the review")
	require.Len(t, run.FollowUps, 1, "only the late non-category finding was deferred")
	assert.Equal(t, "Naming/Comments", run.FollowUps[0].Category)
	assert.Contains(t, run.FollowUps[0].Text, "name the constant")
	assert.Contains(t, readWorktreeDesign(t, run), "- [x] Phase 1 review: fake@alpha",
		"a reviewer whose every late finding was deferred is approved")
}

// TestRunLateCorrectnessAndUncategorizedFindingsBlock checks that a late
// correctness or uncategorized finding keeps the review open while a late Tests
// finding defers, and that the worker's feedback lists only the blocking ones.
func TestRunLateCorrectnessAndUncategorizedFindingsBlock(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadenceTask
	cfg.Implement.Reviewers = []string{"fake"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.MaxRounds = 5
	cfg.Implement.BlockingAfter = 2
	cfg.Implement.LateBlocking = []string{"Correctness", "Docs"}
	fake := &fakeHarness{onReviewer: func(_ *fakeHarness, path string) error {
		switch {
		case strings.HasSuffix(path, "review-t1-a1-1.md"):
			return writeVerdict(path, "changes", "- [Correctness] work.txt:1 — the first bug. Fix: guard it.")
		case strings.HasSuffix(path, "review-t1-a2-1.md"):
			return writeVerdict(path, "changes", "- [Correctness] work.txt:1 — the second bug. Fix: guard it.")
		case strings.HasSuffix(path, "review-t1-a3-1.md"):
			return writeVerdict(path, "changes",
				"- [Correctness] work.txt:1 — a late correctness bug. Fix: guard it.\n"+
					"- a finding with no category label\n"+
					"- [Tests] work.txt:1 — no test covers the fix. Fix: add one.")
		}
		return writeVerdict(path, "approve", "")
	}}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.NotEmpty(t, reviewPrompt(fake, "review-t1-a4-1.md").Prompt,
		"late correctness and uncategorized findings spend another round")
	require.Len(t, run.FollowUps, 1)
	assert.Equal(t, "Tests", run.FollowUps[0].Category)

	fake.mu.Lock()
	defer fake.mu.Unlock()
	feedbackSeen := false
	for _, req := range fake.workerRequests {
		if req.Step.Kind != orchestrate.StepTask || !strings.Contains(req.Prompt, "a late correctness bug") {
			continue
		}
		feedbackSeen = true
		assert.Contains(t, req.Prompt, "a finding with no category label",
			"an uncategorized finding reaches the worker")
		assert.NotContains(t, req.Prompt, "no test covers the fix",
			"a deferred finding stays out of the worker's feedback")
	}
	assert.True(t, feedbackSeen, "a fix turn read the late round's feedback")
}

// TestRunLateDeferralSurvivesResume checks that the cumulative review round,
// not the reset Cursor.Round, decides the cutoff after a resume, and that a
// fresh reviewer session still defers the same late finding.
func TestRunLateDeferralSurvivesResume(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runOnePhaseDesign)
	cfg.Implement.ReviewCadence = config.CadencePhase
	cfg.Implement.Reviewers = []string{"fake@alpha"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.MaxRounds = 1
	cfg.Implement.BlockingAfter = 1
	cfg.Implement.LateBlocking = []string{"Correctness", "Docs"}
	finding := "- [Naming/Comments] work.txt:1 — name the constant. Fix: rename it."
	first := &fakeHarness{onReviewer: func(_ *fakeHarness, path string) error {
		return writeVerdict(path, "changes", finding)
	}}

	stopped, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, stopped)
	require.NotNil(t, stopped.Review, "the rejected round is saved")
	assert.Equal(t, 1, stopped.Review.Rounds)
	assert.Empty(t, stopped.FollowUps, "round 1 is not past the cutoff")

	store := orchestrate.NewStore(dir)
	saved, loadErr := store.Load(stopped.ID)
	require.NoError(t, loadErr)
	require.NotNil(t, saved.Review)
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
		if strings.HasSuffix(path, "review-p1-a2-1.md") {
			current, readErr := store.Load(stopped.ID)
			require.NoError(t, readErr)
			if current.Review != nil {
				roundsBeforeReview = current.Review.Rounds
			}
		}
		return writeVerdict(path, "changes", finding)
	}

	run, resumedOutput, err := resumeRun(t, dir, cfg, resumed, stopped.ID)
	require.NoError(t, err, resumedOutput)
	require.Equal(t, orchestrate.Done, run.Status)
	assert.Equal(t, 1, roundsBeforeReview, "the cumulative count continues from the saved round")
	assert.Nil(t, run.Review, "the deferred approval clears the review")
	require.Len(t, run.FollowUps, 1)
	assert.Equal(t, "Naming/Comments", run.FollowUps[0].Category)
	assert.Contains(t, readWorktreeDesign(t, run), "- [x] Phase 1 review: fake@alpha")
}

// TestRunParallelLaneFollowUpsMergeOnLand checks that a parallel lane's deferred
// findings join the run when the lane lands, instead of staying in lane state.
func TestRunParallelLaneFollowUpsMergeOnLand(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runParallelDesign)
	cfg.Implement.Teams = 2
	cfg.Implement.Reviewers = []string{"fake"}
	cfg.Implement.Final.Reviewers = nil
	cfg.Implement.BlockingAfter = 0
	cfg.Implement.LateBlocking = []string{"Correctness", "Docs"}
	fake := &fakeHarness{skipWorkWrite: true}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }
	fake.onReviewer = func(_ *fakeHarness, path string) error {
		switch {
		case strings.Contains(path, "review-t1-"):
			return writeVerdict(path, "changes", "- [Tests] phase 1 lane has no test. Fix: add one.")
		case strings.Contains(path, "review-t2-"):
			return writeVerdict(path, "changes", "- [Naming/Comments] phase 2 lane has a poor name. Fix: rename it.")
		}
		return writeVerdict(path, "approve", "")
	}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.Len(t, run.FollowUps, 2, "each landed lane's deferred findings join the run")
	assert.Equal(t, "Tests", run.FollowUps[0].Category)
	assert.Equal(t, "Naming/Comments", run.FollowUps[1].Category)
	assert.NotContains(t, readWorktreeDesign(t, run), "- [ ]")
}
