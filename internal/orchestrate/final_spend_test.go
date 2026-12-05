package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// TestRunFinalGateSpendSurvivesResume covers the hold-blocked-turns undercount:
// a gate that spends across two processes must still put every round in one
// final checkpoint, and the run total must not count it twice.
func TestRunFinalGateSpendSurvivesResume(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha"}
	cfg.Implement.Final.MaxRounds = 1

	workerUsage := &harness.Usage{InputTokens: 10, OutputTokens: 2, CostUSD: 0.25, HasCost: true}
	reviewerUsage := &harness.Usage{InputTokens: 20, OutputTokens: 4, CostUSD: 0.50, HasCost: true}
	first := &fakeHarness{
		usage:         workerUsage,
		reviewerUsage: reviewerUsage,
		onReviewer: func(_ *fakeHarness, path string) error {
			return writeVerdict(path, "changes", "- keep fixing")
		},
	}

	run, output, err := startRun(t, dir, cfg, first, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	assert.Contains(t, run.StopReason, "max rounds")
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageFix, run.Gate.Stage)

	// The first process spent one final worker turn and two review rounds.
	const firstSpent = 0.25 + 2*0.50
	assert.InDelta(t, firstSpent, run.Gate.Spent.CostUSD, 1e-9,
		"the stopped gate keeps the spend its checkpoints do not hold")
	assert.Equal(t, 1*workerUsage.InputTokens+2*reviewerUsage.InputTokens, run.Gate.Spent.InputTokens)

	checkpointCost := 0.0
	for _, checkpoint := range run.Checkpoints {
		checkpointCost += checkpoint.Usage.CostUSD
	}
	assert.InDelta(t, checkpointCost+firstSpent, run.Usage(orchestrate.RunScope()).CostUSD, 1e-9,
		"run usage counts the saved gate spend before approval")

	resuming := &fakeHarness{usage: workerUsage, reviewerUsage: reviewerUsage}
	run, output, err = startRun(t, dir, cfg, resuming, true)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.Equal(t, orchestrate.GateStageApproved, run.Gate.Stage)
	assert.True(t, run.Gate.Spent.Empty(), "approval moves the spend into a checkpoint")

	last := run.Checkpoints[len(run.Checkpoints)-1]
	require.Equal(t, "final", last.Name)
	assert.True(t, last.Final)
	// Resume spent one more worker turn and one approving review round on top
	// of the first process.
	assert.InDelta(t, firstSpent+0.25+0.50, last.Usage.CostUSD, 1e-9,
		"the final checkpoint holds every round across both processes")

	var total orchestrate.Usage
	for _, checkpoint := range run.Checkpoints {
		total = total.Add(checkpoint.Usage)
	}
	assert.InDelta(t, total.CostUSD, run.Usage(orchestrate.RunScope()).CostUSD, 1e-9,
		"nothing is counted twice after approval")
}

// TestRunFinalGateFirstReviewSpendFoldsIntoLastCheckpoint covers a gate that
// approves on its first review: it writes no final checkpoint, so its spend
// must land in the checkpoint the summary re-snapshots.
func TestRunFinalGateFirstReviewSpendFoldsIntoLastCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	cfg.Implement.ReviewCadence = config.CadenceChange
	cfg.Implement.Final.Reviewers = []string{"fake@alpha"}

	reviewerUsage := &harness.Usage{InputTokens: 20, OutputTokens: 4, CostUSD: 0.50, HasCost: true}
	fake := &fakeHarness{reviewerUsage: reviewerUsage}

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	require.Equal(t, orchestrate.Done, run.Status)
	require.NotNil(t, run.Gate)
	assert.True(t, run.Gate.Spent.Empty(), "approval clears the gate's spend")

	last := run.Checkpoints[len(run.Checkpoints)-1]
	assert.False(t, last.Final, "a first-review approval writes no final checkpoint")
	assert.InDelta(t, 0.50, last.Usage.CostUSD, 1e-9,
		"the last checkpoint keeps the approving review's spend")

	var total orchestrate.Usage
	for _, checkpoint := range run.Checkpoints {
		total = total.Add(checkpoint.Usage)
	}
	assert.InDelta(t, total.CostUSD, run.Usage(orchestrate.RunScope()).CostUSD, 1e-9,
		"the folded spend is counted once")
}
