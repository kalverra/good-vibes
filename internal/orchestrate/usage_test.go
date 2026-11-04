package orchestrate_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// usageCheckpoint returns the named checkpoint from a run.
func usageCheckpoint(t *testing.T, run *orchestrate.Run, name string) orchestrate.Checkpoint {
	t.Helper()
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Name == name {
			return checkpoint
		}
	}
	t.Fatalf("checkpoint %q not found", name)
	return orchestrate.Checkpoint{}
}

// checkpointNames lists the run's checkpoint names for a failure message.
func checkpointNames(run *orchestrate.Run) []string {
	names := make([]string, 0, len(run.Checkpoints))
	for _, checkpoint := range run.Checkpoints {
		names = append(names, checkpoint.Name)
	}
	return names
}

func TestRunCapturesStreamUsageWithoutObserver(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	workerUsage := &harness.Usage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5, CostUSD: 0.02, HasCost: true,
	}
	reviewerUsage := &harness.Usage{
		InputTokens: 40, OutputTokens: 8, CacheReadTokens: 2, CostUSD: 0.01, HasCost: true,
	}
	fake := &fakeHarness{usage: workerUsage, reviewerUsage: reviewerUsage}

	// startRun leaves Observer nil, which is the plain path a Herdr terminal
	// takes. The stream narrator must still collect worker and reviewer usage.
	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Nil(t, run.InFlight, "an approved task clears its in-flight window")

	checkpoint := usageCheckpoint(t, run, "task-1")
	assert.Equal(t, 140, checkpoint.InputTokens)
	assert.Equal(t, 28, checkpoint.OutputTokens)
	assert.Equal(t, 7, checkpoint.CacheReadTokens)
	assert.InDelta(t, 0.03, checkpoint.CostUSD, 1e-9)
	assert.True(t, checkpoint.HasCost)
	require.Contains(t, checkpoint.Roles, "worker")
	require.Contains(t, checkpoint.Roles, "reviewer-1")
	assert.Equal(t, orchestrate.RoleUsage{
		InputTokens: 100, OutputTokens: 20, CacheReadTokens: 5, CostUSD: 0.02, HasCost: true,
	}, checkpoint.Roles["worker"])
	assert.Equal(t, orchestrate.RoleUsage{
		InputTokens: 40, OutputTokens: 8, CacheReadTokens: 2, CostUSD: 0.01, HasCost: true,
	}, checkpoint.Roles["reviewer-1"])
}

func TestRunPersistsInFlightUsageBeforeCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProject(t)
	workerUsage := &harness.Usage{
		InputTokens: 60, OutputTokens: 12, CacheReadTokens: 3, CostUSD: 0.04, HasCost: true,
	}
	reviewerUsage := &harness.Usage{
		InputTokens: 20, OutputTokens: 4, CostUSD: 0.01, HasCost: true,
	}
	// The worker turn finishes, then the first reviewer blocks. The run stops
	// before the task checkpoints, so state.json must hold the worker's usage.
	blocking := &fakeHarness{usage: workerUsage, blockReviewerCall: 1}

	run, output, err := startRun(t, dir, cfg, blocking, false)
	require.ErrorIs(t, err, orchestrate.ErrStopped, output)
	require.NotNil(t, run)
	assert.NotContains(t, checkpointNames(run), "task-1", "the blocked task never checkpointed")

	stored, loadErr := orchestrate.NewStore(dir).Latest(runSlug)
	require.NoError(t, loadErr)
	require.NotNil(t, stored.InFlight, "state.json keeps the turn that already ran")
	assert.Equal(t, 60, stored.InFlight.InputTokens)
	assert.Equal(t, 12, stored.InFlight.OutputTokens)
	assert.Equal(t, 3, stored.InFlight.CacheReadTokens)
	assert.InDelta(t, 0.04, stored.InFlight.CostUSD, 1e-9)
	require.Contains(t, stored.InFlight.Roles, "worker")
	assert.Equal(t, orchestrate.RoleUsage{
		InputTokens: 60, OutputTokens: 12, CacheReadTokens: 3, CostUSD: 0.04, HasCost: true,
	}, stored.InFlight.Roles["worker"])

	resumed := &fakeHarness{usage: workerUsage, reviewerUsage: reviewerUsage}
	done, output, err := startRun(t, dir, cfg, resumed, true)
	require.NoError(t, err, output)
	assert.Nil(t, done.InFlight, "the approved task folds in-flight usage into its checkpoint")

	checkpoint := usageCheckpoint(t, done, "task-1")
	require.Contains(t, checkpoint.Roles, "worker")
	require.Contains(t, checkpoint.Roles, "reviewer-1")
	assert.Equal(t, 60, checkpoint.Roles["worker"].InputTokens)
	assert.Equal(t, 20, checkpoint.Roles["reviewer-1"].InputTokens)
}

func TestParallelLaneUsageFoldsIntoPhaseCheckpoint(t *testing.T) {
	t.Parallel()
	dir, cfg := newRunProjectWithDesign(t, runSequentialThenParallelDesign)
	cfg.Implement.Teams = 2
	usage := &harness.Usage{
		InputTokens: 10, OutputTokens: 2, CacheReadTokens: 1, CostUSD: 0.05, HasCost: true,
	}
	fake := &fakeHarness{skipWorkWrite: true, usage: usage}
	fake.onWorker = func(_ *fakeHarness, req harness.Request) error { return laneWork(req) }

	run, output, err := startRun(t, dir, cfg, fake, false)
	require.NoError(t, err, output)
	assert.Nil(t, run.Group, "the group lands before the run finishes")

	for _, name := range []string{"phase-2", "phase-3"} {
		checkpoint := usageCheckpoint(t, run, name)
		assert.Equal(t, 10, checkpoint.InputTokens, name)
		assert.Equal(t, 2, checkpoint.OutputTokens, name)
		assert.Equal(t, 1, checkpoint.CacheReadTokens, name)
		assert.InDelta(t, 0.05, checkpoint.CostUSD, 1e-9, name)
		require.Contains(t, checkpoint.Roles, "worker", name)
		assert.Equal(t, orchestrate.RoleUsage{
			InputTokens: 10, OutputTokens: 2, CacheReadTokens: 1, CostUSD: 0.05, HasCost: true,
		}, checkpoint.Roles["worker"], name)
	}
}
