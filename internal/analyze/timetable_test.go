package analyze

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func TestTimetableTaskAddsUp(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	sample, ok := findSample(digest.Timetable.samples, "20261101-090000-current-change", scopeTask, 1)
	require.True(t, ok, "the current-format run's first task has a sample")
	assert.Equal(t, 40*time.Minute, sample.wall)
	assert.Equal(t, 2*time.Minute, sample.worker)
	assert.Equal(t, 4100*time.Millisecond, sample.verify)
	assert.Equal(t, 2, sample.rounds)
	assert.Equal(t, sample.wall, sample.worker+sample.verify+sample.other)
}

func TestTimetableRunTotalsUseDoneRuns(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	assert.Equal(t, 3, digest.Timetable.Runs.Samples, "the stopped run adds no run wall time")

	_, stopped := findSample(digest.Timetable.samples, "20261103-090000-stopped-change", scopeTask, 1)
	assert.True(t, stopped, "a stopped run's finished task still times the task pool")
}

func TestTimetablePhaseTotals(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	require.Len(t, digest.Timetable.Phases, 1)
	phase := digest.Timetable.Phases[0]
	assert.Equal(t, 1, phase.Phase)
	assert.Equal(t, 4, phase.Samples, "one sample per run with a timed phase")
	assert.Equal(t, (60 * time.Minute).Milliseconds(), phase.WallMS,
		"phase wall sums its task and phase checkpoints per run before the median")
	assert.Equal(t, phase.WallMS, phase.WorkerMS+phase.VerifyMS+phase.OtherMS,
		"other is the residual of the medians, so the buckets add up")
}

func TestTimetableChecks(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	checks := map[string]CheckTiming{}
	for _, check := range digest.Timetable.Checks {
		checks[check.Name] = check
	}

	test := checks["test"]
	assert.Equal(t, 3, test.Gates)
	assert.Equal(t, 2, test.Passed)
	assert.Equal(t, 1, test.Failed)
	assert.Equal(t, int64(9100), test.TotalMS)
	assert.Equal(t, int64(3000), test.MedianMS)
	assert.Equal(t, int64(4100), test.P90MS)
	assert.InDelta(t, 0.1356, test.Share, 1e-9)

	lint := checks["lint"]
	assert.Equal(t, 2, lint.Gates)
	assert.Equal(t, 1, lint.Reused, "a reused pass counts as a gate but adds no time")
	assert.Zero(t, lint.TotalMS)

	docs := checks["docs"]
	assert.Equal(t, 1, docs.Skipped)
	assert.Zero(t, docs.TotalMS)

	race := checks["race"]
	assert.Equal(t, 1, race.Gates)
	assert.Equal(t, int64(58000), race.TotalMS, "a final-only check still counts in the table")
	assert.InDelta(t, 0.8644, race.Share, 1e-9)
}

func TestTimetableReviewScopes(t *testing.T) {
	t.Parallel()

	digest := buildFixture(t, Options{})
	scopes := map[string]ReviewScope{}
	for _, scope := range digest.Timetable.Reviews {
		scopes[scope.Scope] = scope
	}

	task := scopes[scopeTask]
	assert.Equal(t, 7, task.Reviews)
	assert.Equal(t, 1, task.Approved)
	assert.Equal(t, 5, task.Rejected)
	assert.Equal(t, 1, task.Unreadable)
	assert.Equal(t, 8, task.Findings)
	assert.InDelta(t, 1.6, task.PerRejection, 1e-9)

	handoff := scopes[scopeHandoff]
	assert.Equal(t, 1, handoff.Rejected)
	assert.Equal(t, 1, handoff.Findings)

	final := scopes[scopeFinal]
	assert.Equal(t, 1, final.Approved)
	assert.Zero(t, final.Findings)
}

func TestParseVerifyName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want verifyMeta
	}{
		{"verify-p2-t5-a3.log", verifyMeta{scope: scopeTask, phase: 2, task: 5}},
		{"verify-p1-t1-r2.log", verifyMeta{scope: scopeTask, phase: 1, task: 1}},
		{"verify-p3-review-a1.log", verifyMeta{scope: scopePhase, phase: 3}},
		{"verify-p3-review-r2.log", verifyMeta{scope: scopePhase, phase: 3}},
		{"verify-final-a4.log", verifyMeta{scope: scopeFinal}},
		{"verify-final-r1.log", verifyMeta{scope: scopeFinal}},
		{"verify-r2.log", verifyMeta{}},
		{"verify-integrate-panel-r1.log", verifyMeta{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, parseVerifyName(test.name))
		})
	}
}

func TestTimetableRunWithoutTiming(t *testing.T) {
	t.Parallel()

	store := orchestrate.NewStore(t.TempDir())
	require.NoError(t, store.Save(&orchestrate.Run{
		ID:      "20261101-090000-no-timing",
		Slug:    "no-timing",
		Status:  orchestrate.Done,
		Started: "2026-11-01T09:00:00Z",
		Checkpoints: []orchestrate.Checkpoint{{
			Name: "task-1", Phase: 1, Task: 1,
		}},
	}))

	digest, err := Build(store, Options{Now: fixedNow})
	require.NoError(t, err)
	assert.Equal(t, 1, digest.Coverage.Runs, "the run still counts in coverage")
	assert.Zero(t, digest.Coverage.RunsWithTaskTiming)
	assert.Zero(t, digest.Timetable.Runs.Samples)
	assert.Zero(t, digest.Timetable.Task.Samples)
	assert.Empty(t, digest.Timetable.Tasks)
	assert.Empty(t, digest.Timetable.Phases)
}

// findSample looks up one timed work unit in a run.
func findSample(samples []timingSample, run, scope string, task int) (timingSample, bool) {
	for _, sample := range samples {
		if sample.run == run && sample.scope == scope && (task == 0 || sample.task == task) {
			return sample, true
		}
	}
	return timingSample{}, false
}
