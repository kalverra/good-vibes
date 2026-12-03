package orchestrate_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// ledgerMS converts a duration to the milliseconds a ledger field uses.
func ledgerMS(d time.Duration) int64 {
	return d.Milliseconds()
}

// ledgerBucket finds one bucket by label.
func ledgerBucket(ledger orchestrate.TimeLedger, label string) (orchestrate.TimeBucket, bool) {
	for _, bucket := range ledger.Buckets {
		if bucket.Label == label {
			return bucket, true
		}
	}
	return orchestrate.TimeBucket{}, false
}

// ledgerBucketTotal sums every bucket.
func ledgerBucketTotal(ledger orchestrate.TimeLedger) int64 {
	var total int64
	for _, bucket := range ledger.Buckets {
		total += bucket.DurationMS
	}
	return total
}

func TestBuildTimeLedgerSplitsAFullRun(t *testing.T) {
	t.Parallel()
	usage := orchestrate.Usage{
		DurationMS: ledgerMS(20 * time.Minute),
		ModelMS:    ledgerMS(6 * time.Minute),
		CommandMS:  ledgerMS(3 * time.Minute),
		VerifyMS:   ledgerMS(2 * time.Minute),
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: ledgerMS(10 * time.Minute),
				ModelMS:    ledgerMS(6 * time.Minute),
				CommandMS:  ledgerMS(3 * time.Minute),
			},
			"reviewer-1": {DurationMS: ledgerMS(3 * time.Minute)},
		},
	}

	ledger := orchestrate.BuildTimeLedger(usage, nil, nil)

	want := []struct {
		label string
		ms    int64
	}{
		{"Worker model", ledgerMS(6 * time.Minute)},
		{"Worker commands", ledgerMS(3 * time.Minute)},
		{"Worker other", ledgerMS(1 * time.Minute)},
		{"Gate checks", ledgerMS(2 * time.Minute)},
		{"Review", ledgerMS(3 * time.Minute)},
		{"Other", ledgerMS(5 * time.Minute)},
	}
	assert.True(t, ledger.HasSplit)
	assert.Len(t, ledger.Buckets, len(want))
	for _, w := range want {
		got, ok := ledgerBucket(ledger, w.label)
		assert.True(t, ok, "missing %q row", w.label)
		assert.Equal(t, w.ms, got.DurationMS, w.label)
		assert.InDelta(t, float64(w.ms)/float64(usage.DurationMS), got.Share, 0.0001)
	}
	assert.Equal(t, usage.DurationMS, ledgerBucketTotal(ledger), "the table sums to the Duration")
	assert.Zero(t, ledger.OverlapMS)
}

func TestBuildTimeLedgerLabelsAnUnsplitWorker(t *testing.T) {
	t.Parallel()
	usage := orchestrate.Usage{
		DurationMS: ledgerMS(12 * time.Minute),
		VerifyMS:   ledgerMS(1 * time.Minute),
		Roles: map[string]orchestrate.Usage{
			"worker": {DurationMS: ledgerMS(10 * time.Minute)},
		},
	}

	ledger := orchestrate.BuildTimeLedger(usage, nil, nil)

	assert.False(t, ledger.HasSplit)
	worker, ok := ledgerBucket(ledger, "Worker (split unknown)")
	assert.True(t, ok)
	assert.Equal(t, ledgerMS(10*time.Minute), worker.DurationMS)
	checks, ok := ledgerBucket(ledger, "Gate checks")
	assert.True(t, ok)
	assert.Equal(t, ledgerMS(time.Minute), checks.DurationMS)
	other, ok := ledgerBucket(ledger, "Other")
	assert.True(t, ok)
	assert.Equal(t, ledgerMS(time.Minute), other.DurationMS)
	assert.Equal(t, usage.DurationMS, ledgerBucketTotal(ledger))
}

func TestBuildTimeLedgerReportsAnOverlap(t *testing.T) {
	t.Parallel()
	usage := orchestrate.Usage{
		DurationMS: ledgerMS(10 * time.Minute),
		VerifyMS:   ledgerMS(1 * time.Minute),
		Roles: map[string]orchestrate.Usage{
			"worker": {
				DurationMS: ledgerMS(8 * time.Minute),
				ModelMS:    ledgerMS(4 * time.Minute),
				CommandMS:  ledgerMS(2 * time.Minute),
			},
			"reviewer-1": {DurationMS: ledgerMS(5 * time.Minute)},
		},
	}

	ledger := orchestrate.BuildTimeLedger(usage, nil, nil)

	assert.Equal(t, ledgerMS(4*time.Minute), ledger.OverlapMS, "the buckets run 4m past the window")
	overlap, ok := ledgerBucket(ledger, "Overlap")
	assert.True(t, ok, "the ledger returns an Overlap row")
	assert.Equal(t, ledgerMS(4*time.Minute), overlap.DurationMS)
	_, ok = ledgerBucket(ledger, "Other")
	assert.False(t, ok, "overlap leaves no Other row")
	for _, bucket := range ledger.Buckets {
		assert.Positive(t, bucket.DurationMS, "%s must not be negative", bucket.Label)
	}
}

func TestBuildTimeLedgerJoinsDuplicateWork(t *testing.T) {
	t.Parallel()
	commands := []orchestrate.CommandStat{
		{Command: "go test -short ./...", Kind: "test", Check: "test", Count: 3, DurationMS: ledgerMS(3 * time.Minute)},
		{Command: "go test ./internal/fix/", Kind: "test", Count: 2, DurationMS: ledgerMS(2 * time.Minute)},
	}
	checks := []orchestrate.CheckState{
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: ledgerMS(4 * time.Minute)},
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: ledgerMS(3 * time.Minute)},
		{Name: "test", State: orchestrate.CheckPassed, Reused: true, ReusedFrom: "agent p1 t1"},
		{Name: "lint", State: orchestrate.CheckPassed, DurationMS: ledgerMS(time.Minute)},
	}

	ledger := orchestrate.BuildTimeLedger(orchestrate.Usage{}, commands, checks)

	if assert.Len(t, ledger.Duplicates, 1, "only a command matching a full check is duplicate work") {
		duplicate := ledger.Duplicates[0]
		assert.Equal(t, "test", duplicate.Check)
		assert.Equal(t, 3, duplicate.Runs)
		assert.Equal(t, ledgerMS(3*time.Minute), duplicate.DurationMS)
		assert.Equal(t, 2, duplicate.GateRuns)
		assert.Equal(t, ledgerMS(7*time.Minute), duplicate.GateMS)
		assert.Equal(t, 1, duplicate.GateReused)
	}
}

func TestBuildTimeLedgerReadsGateRowsFromTheRun(t *testing.T) {
	t.Parallel()
	run := summaryDoneRun()
	run.Checkpoints[0].Usage.VerifyMS = ledgerMS(time.Minute)
	run.Commands = []orchestrate.CommandStat{
		{Command: "go test -short ./...", Kind: "test", Check: "test", Count: 2, DurationMS: ledgerMS(2 * time.Minute)},
	}
	run.Checks = []orchestrate.CheckState{
		{Name: "test", State: orchestrate.CheckPassed, DurationMS: ledgerMS(4 * time.Minute)},
	}
	run.Gate.Checks = []orchestrate.CheckState{
		{Name: "test", State: orchestrate.CheckPassed, Reused: true, ReusedFrom: "agent p1 t1"},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	assert.Contains(t, summary, "## Where the time went")
	assert.Contains(t, summary, "| `go test -short ./...` | test | 2 | 2m0s |")
	assert.Contains(t, summary, "the gate ran `test` 1 time, 4m0s")
}

func TestBuildSummaryWritesWhereTheTimeWent(t *testing.T) {
	t.Parallel()
	run := &orchestrate.Run{
		ID:      "20261203-120000-run-time-ledger",
		Slug:    "run-time-ledger",
		Status:  orchestrate.Done,
		Started: "2026-12-03T12:00:00Z",
		Updated: "2026-12-03T12:20:00Z",
		Checkpoints: []orchestrate.Checkpoint{{
			Name: "task-1", Phase: 1, Task: 1,
			Usage: orchestrate.Usage{
				DurationMS: ledgerMS(20 * time.Minute),
				ModelMS:    ledgerMS(6 * time.Minute),
				CommandMS:  ledgerMS(3 * time.Minute),
				VerifyMS:   ledgerMS(2 * time.Minute),
				Roles: map[string]orchestrate.Usage{
					"worker": {
						DurationMS: ledgerMS(10 * time.Minute),
						ModelMS:    ledgerMS(6 * time.Minute),
						CommandMS:  ledgerMS(3 * time.Minute),
					},
					"reviewer-1": {DurationMS: ledgerMS(3 * time.Minute)},
				},
			},
		}},
		Commands: []orchestrate.CommandStat{
			{
				Command: "go test -short ./...", Kind: "test", Check: "test",
				Count: 3, DurationMS: ledgerMS(3 * time.Minute),
			},
			{Command: "golangci-lint run ./...", Kind: "lint", Count: 1, DurationMS: ledgerMS(time.Minute)},
		},
	}

	summary := orchestrate.BuildSummary(run, summaryTodo(), summaryDoneHandoffs())

	totals := strings.Index(summary, "## Totals")
	time := strings.Index(summary, "## Where the time went")
	phases := strings.Index(summary, "## Phases")
	assert.Greater(t, time, totals, "the ledger follows the totals")
	assert.Less(t, time, phases, "the ledger comes before the phases")
	assert.Contains(t, summary, "| Worker model | 6m0s | 30% |\n")
	assert.Contains(t, summary, "| Worker commands | 3m0s | 15% |\n")
	assert.Contains(t, summary, "| Worker other | 1m0s | 5% |\n")
	assert.Contains(t, summary, "| Gate checks | 2m0s | 10% |\n")
	assert.Contains(t, summary, "| Review | 3m0s | 15% |\n")
	assert.Contains(t, summary, "| Other | 5m0s | 25% |\n")
	assert.Contains(t, summary, "Slowest commands:")
	assert.Contains(t, summary, "| `go test -short ./...` | test | 3 | 3m0s |")
	assert.Contains(t, summary, "Duplicate work:")
	assert.Contains(t, summary, "- `go test -short ./...`: 3 runs, 3m0s; the gate recorded no `test` run.")
}

func TestBuildSummaryOmitsWhereTheTimeWentForAnOldRun(t *testing.T) {
	t.Parallel()
	summary := orchestrate.BuildSummary(summaryDoneRun(), summaryTodo(), summaryDoneHandoffs())
	assert.NotContains(t, summary, "## Where the time went",
		"a run with no ledger field keeps its old summary shape")
}
