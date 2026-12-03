package orchestrate

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/closing"
)

func TestBuildReportCollectsStatsReviewAndDocs(t *testing.T) {
	t.Parallel()
	run := &Run{
		Slug:        "rate-limit-api",
		Status:      Done,
		Checkpoints: []Checkpoint{{Name: "a"}, {Name: "b"}},
		PR:          &PRState{Number: 12, URL: "https://example.test/pr/12"},
		Gate: &GateState{
			Stage: GateStageApproved,
			Round: 2,
			Verdicts: []GateVerdict{
				{Reviewer: "claude:top", Approved: true},
				{Reviewer: "codex:high", Approved: false, Issues: 1},
			},
			Issues:  []string{"one"},
			Checked: []DocCheck{{Path: "docs/a.md", Updated: true}, {Path: "docs/b.md"}},
		},
		Closeout: &CloseoutState{Status: closing.CloseoutWritten},
		Close:    &closing.State{Status: closing.CloseDone, ADRPath: "docs/decisions/rate-limit-api.md"},
	}

	report := BuildReport(run, ReportCounts{TasksDone: 5, TasksTotal: 6, Phases: 2})

	assert.Equal(t, "rate-limit-api", report.Slug)
	assert.Equal(t, "done", report.Outcome)
	assert.False(t, report.Stopped())
	assert.Equal(t, 5, report.TasksDone)
	assert.Equal(t, 6, report.TasksTotal)
	assert.Equal(t, 2, report.Phases)
	assert.Equal(t, 2, report.Checkpoints)
	require.NotNil(t, report.Review)
	assert.Equal(t, ReportReview{Approved: 1, Total: 2, Rounds: 2, Verify: "no commands configured"}, *report.Review)
	assert.Equal(t, []string{"one"}, report.Issues)
	assert.Equal(t, 2, report.DocsChecked)
	assert.Equal(t, 1, report.DocsUpdated)
	assert.Empty(t, report.Closeout, "a written close-out needs no line")
	assert.Equal(t, "closed (docs/decisions/rate-limit-api.md)", report.Close)
	assert.Equal(t, 12, report.PR.Number)
}

func TestBuildReportCarriesSpendPerModel(t *testing.T) {
	t.Parallel()
	run := &Run{Slug: "demo", Status: Done}
	run.Checkpoints = []Checkpoint{{Usage: Usage{
		DurationMS:      90_000,
		CostUSD:         1.5,
		HasCost:         true,
		InputTokens:     1000,
		CacheReadTokens: 750,
		OutputTokens:    200,
		Models: map[string]Usage{
			"claude-opus": {InputTokens: 800, OutputTokens: 150, CostUSD: 1.2, HasCost: true},
			"gpt-mini":    {InputTokens: 200, OutputTokens: 50, CostUSD: 0.3, HasCost: true},
		},
	}}}

	report := BuildReport(run, ReportCounts{})

	assert.Equal(t, 90*time.Second, report.Duration)
	assert.InDelta(t, 1.5, report.Cost, 0.0001)
	assert.True(t, report.HasCost)
	assert.Equal(t, ReportTokens{Fresh: 250, CacheRead: 750, Output: 200}, report.Tokens)
	assert.True(t, report.HasCacheHit)
	assert.InDelta(t, 0.75, report.CacheHit, 0.0001)
	require.Len(t, report.Models, 2)
	assert.Equal(t, "claude-opus", report.Models[0].Name, "highest spend first")
	assert.Equal(t, 950, report.Models[0].Tokens)
}

func TestBuildReportCarriesWhereTheTimeWent(t *testing.T) {
	t.Parallel()
	run := &Run{Slug: "demo", Status: Done}
	run.Checkpoints = []Checkpoint{{Usage: Usage{
		DurationMS: 120_000,
		VerifyMS:   10_000,
		Roles: map[string]Usage{
			"worker": {DurationMS: 90_000, ModelMS: 60_000, CommandMS: 20_000},
		},
	}}}

	report := BuildReport(run, ReportCounts{})

	require.NotNil(t, report.Time)
	assert.True(t, report.Time.HasSplit)
	assert.InDelta(t, 1.0, bucketShare(report.Time), 0.0001)
	assert.Equal(t, []string{
		"Worker model",
		"Worker commands",
		"Worker other",
		"Gate checks",
		"Other",
	}, bucketLabels(report.Time))
}

func TestBuildReportWithoutALedgerHasNoTime(t *testing.T) {
	t.Parallel()
	run := &Run{Slug: "demo", Status: Done}
	run.Checkpoints = []Checkpoint{{Usage: Usage{DurationMS: 90_000}}}

	assert.Nil(t, BuildReport(run, ReportCounts{}).Time, "an older run keeps the short report")
}

// bucketLabels names each bucket in order.
func bucketLabels(ledger *TimeLedger) []string {
	labels := make([]string, 0, len(ledger.Buckets))
	for _, bucket := range ledger.Buckets {
		labels = append(labels, bucket.Label)
	}
	return labels
}

// bucketShare adds up the bucket shares a reader reconciles with the duration.
func bucketShare(ledger *TimeLedger) float64 {
	var total float64
	for _, bucket := range ledger.Buckets {
		total += bucket.Share
	}
	return total
}

func TestBuildReportOfAStoppedRunKeepsItsReason(t *testing.T) {
	t.Parallel()
	run := &Run{
		Slug:       "demo",
		Status:     Stopped,
		StopReason: "max rounds",
		Gate: &GateState{
			Stage:    GateStageReview,
			Round:    3,
			Verdicts: []GateVerdict{{Reviewer: "claude:top", Issues: 8}},
		},
		Closeout: &CloseoutState{Status: closing.CloseoutFailed, Reason: "timeout"},
	}

	report := BuildReport(run, ReportCounts{})

	assert.True(t, report.Stopped())
	assert.Equal(t, "max rounds", report.StopReason)
	assert.Equal(t, 0, report.Review.Approved)
	assert.Equal(t, "not written (timeout)", report.Closeout)
}

func TestBuildReportWithoutAGateHasNoReview(t *testing.T) {
	t.Parallel()
	report := BuildReport(&Run{Slug: "demo", Status: Done}, ReportCounts{})

	assert.Nil(t, report.Review)
	assert.Empty(t, report.Issues)
	assert.Empty(t, report.Models)
}

func TestBuildReportCarriesTheShipSection(t *testing.T) {
	t.Parallel()
	run := &Run{
		Slug:       "demo",
		Status:     Done,
		Branch:     "gv/demo",
		BaseBranch: "main",
		Settings:   RunSettings{Ship: []string{"sign", "merge"}},
		Sync: &SyncState{
			From:     strings.Repeat("a", 40),
			To:       strings.Repeat("b", 40),
			Resolved: []string{"a.go"},
			Folded:   []string{"task-2"},
		},
		Ship: &ShipState{
			Commits:      3,
			Signed:       true,
			Merged:       strings.Repeat("b", 40),
			MergedBranch: "main",
			Pushed:       true,
		},
	}

	report := BuildReport(run, ReportCounts{})

	require.NotNil(t, report.Ship)
	assert.True(t, report.Ship.Synced)
	assert.Equal(t, "main aaaaaaa → bbbbbbb; resolved a.go; folded 1 checkpoint(s)", report.Ship.SyncLine())
	assert.Equal(t, "3 commits, signed", report.Ship.CommitsLine())
	assert.Equal(t, "merged into main at bbbbbbb, pushed", report.Ship.ResultLine())
}

func TestBuildReportShowsThePlannedRecipeBeforeShip(t *testing.T) {
	t.Parallel()
	run := &Run{
		Slug:     "demo",
		Status:   Done,
		Settings: RunSettings{Ship: []string{"sign", "pr"}},
	}

	report := BuildReport(run, ReportCounts{})

	require.NotNil(t, report.Ship)
	assert.False(t, report.Ship.Ran)
	assert.Equal(t, "sign, pr", report.Ship.RecipeLine())
	assert.Empty(t, report.Ship.CommitsLine())
	assert.Empty(t, report.Ship.ResultLine())
	assert.Equal(t, "none", report.Ship.SyncLine())
}

func TestBuildReportWithoutAShipHasNoShipSection(t *testing.T) {
	t.Parallel()
	report := BuildReport(&Run{Slug: "demo", Status: Done}, ReportCounts{})

	assert.Nil(t, report.Ship)
}
