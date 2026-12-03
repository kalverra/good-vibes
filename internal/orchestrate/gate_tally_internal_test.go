package orchestrate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/gate"
)

// TestMergeCheckTallyAddsEveryGate checks that a check's live runs and reused
// passes accumulate across gates, in first-seen order, with skipped checks
// left out.
func TestMergeCheckTallyAddsEveryGate(t *testing.T) {
	t.Parallel()
	first := []gate.CheckResult{
		{Name: "test", Status: gate.Failed, Duration: 4 * time.Minute},
		{Name: "lint", Status: gate.Passed, Duration: time.Minute},
		{Name: "build", Status: gate.Skipped},
	}
	second := []gate.CheckResult{
		{Name: "test", Status: gate.Passed, Duration: 3 * time.Minute},
		{Name: "lint", Status: gate.Passed, Reused: &gate.Record{}},
	}

	merged := mergeCheckTally(nil, first)
	merged = mergeCheckTally(merged, second)

	assert.Equal(t, []CheckTally{
		{Name: "test", Runs: 2, DurationMS: (7 * time.Minute).Milliseconds()},
		{Name: "lint", Runs: 1, Reused: 1, DurationMS: time.Minute.Milliseconds()},
	}, merged)
}

// TestMergeCheckTallyKeepsSavedEntries lets a run that already saved a tally
// add to it and recompute the totals.
func TestMergeCheckTallyKeepsSavedEntries(t *testing.T) {
	t.Parallel()
	existing := []CheckTally{{Name: "test", Runs: 8, DurationMS: (14 * time.Minute).Milliseconds()}}

	merged := mergeCheckTally(existing, []gate.CheckResult{
		{Name: "test", Status: gate.Passed, Duration: 2 * time.Minute},
		{Name: "lint", Status: gate.Passed, Duration: time.Minute},
	})

	assert.Equal(t, []CheckTally{
		{Name: "test", Runs: 9, DurationMS: (16 * time.Minute).Milliseconds()},
		{Name: "lint", Runs: 1, DurationMS: time.Minute.Milliseconds()},
	}, merged)
}
