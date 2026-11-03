package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// checkpointRun is a run with two phases and three tasks.
func checkpointRun() *orchestrate.Run {
	return &orchestrate.Run{
		Slug: "rate-limit-api",
		Checkpoints: []orchestrate.Checkpoint{
			{Name: "task-1", Phase: 1, PhaseName: "Storage", Task: 1, Tree: "t1", Message: "Add the table"},
			{Name: "task-2", Phase: 1, PhaseName: "Storage", Task: 2, Tree: "t2", Message: "Add the index"},
			{Name: "task-3", Phase: 2, PhaseName: "API", Task: 3, Tree: "t3", Message: "Add the handler"},
		},
	}
}

func TestCommitPlansPerTask(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerTask)
	require.NoError(t, err)
	require.Len(t, plans, 3)

	assert.Equal(t, []string{"t1", "t2", "t3"}, []string{plans[0].Tree, plans[1].Tree, plans[2].Tree})
	assert.Contains(t, plans[0].Message, "Add the table")
	assert.Contains(t, plans[0].Message, "Change: rate-limit-api")
	assert.Contains(t, plans[0].Message, "Phase 1: Storage")
}

func TestCommitPlansPerPhase(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerPhase)
	require.NoError(t, err)
	require.Len(t, plans, 2)

	assert.Equal(t, "t2", plans[0].Tree, "a phase uses its last checkpoint tree")
	assert.Equal(t, "t3", plans[1].Tree)
	assert.Contains(t, plans[0].Message, "Phase 1: Storage")
	assert.Contains(t, plans[0].Message, "- Add the table")
	assert.Contains(t, plans[0].Message, "- Add the index")
	assert.Contains(t, plans[1].Message, "Phase 2: API")
	assert.Contains(t, plans[1].Message, "- Add the handler")
}

// finalCheckpointRun adds the final gate's checkpoint to the sample run.
func finalCheckpointRun() *orchestrate.Run {
	run := checkpointRun()
	run.Checkpoints = append(run.Checkpoints, orchestrate.Checkpoint{
		Name: "final", Phase: 2, PhaseName: "API", Final: true,
		Tree: "tf", Message: "Final gate fixes",
	})
	return run
}

func TestCommitPlansFinalCheckpointPerTask(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerTask)
	require.NoError(t, err)
	require.Len(t, plans, 4)

	last := plans[len(plans)-1]
	assert.Equal(t, "tf", last.Tree)
	assert.Contains(t, last.Message, "Final gate fixes for rate-limit-api")
	assert.NotContains(t, last.Message, "Phase 2: API",
		"the final gate is not a phase task")
}

func TestCommitPlansFinalCheckpointPerPhase(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerPhase)
	require.NoError(t, err)
	require.Len(t, plans, 3)

	phase := plans[1]
	assert.Equal(t, "t3", phase.Tree)
	assert.Contains(t, phase.Message, "Phase 2: API")
	assert.NotContains(t, phase.Message, "Final gate fixes")

	last := plans[2]
	assert.Equal(t, "tf", last.Tree)
	assert.Contains(t, last.Message, "Final gate fixes for rate-limit-api")
}

func TestCommitPlansFinalCheckpointSquash(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(finalCheckpointRun(), orchestrate.PerSquash)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	assert.Equal(t, "tf", plans[0].Tree)
	assert.Contains(t, plans[0].Message, "Final gate fixes")
}

func TestCommitPlansSquash(t *testing.T) {
	t.Parallel()
	plans, err := orchestrate.CommitPlans(checkpointRun(), orchestrate.PerSquash)
	require.NoError(t, err)
	require.Len(t, plans, 1)

	assert.Equal(t, "t3", plans[0].Tree)
	assert.Contains(t, plans[0].Message, "Complete rate-limit-api")
	assert.Contains(t, plans[0].Message, "Phase 1: Storage")
	assert.Contains(t, plans[0].Message, "Phase 2: API")
}

func TestCommitPlansErrors(t *testing.T) {
	t.Parallel()
	_, err := orchestrate.CommitPlans(nil, orchestrate.PerTask)
	require.Error(t, err)

	_, err = orchestrate.CommitPlans(&orchestrate.Run{Slug: "x"}, orchestrate.PerTask)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no checkpoints")

	_, err = orchestrate.CommitPlans(checkpointRun(), "weekly")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown commit grouping")

	outOfOrder := checkpointRun()
	outOfOrder.Checkpoints[2].Phase = 0
	_, err = orchestrate.CommitPlans(outOfOrder, orchestrate.PerPhase)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "out of order")
}
