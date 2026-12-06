package tui

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

func doneReport() orchestrate.Report {
	return orchestrate.Report{
		Slug:        "rate-limit-api",
		Outcome:     "done",
		Duration:    12*time.Minute + 30*time.Second,
		Cost:        1.5,
		HasCost:     true,
		TasksDone:   5,
		TasksTotal:  5,
		Phases:      2,
		Checkpoints: 7,
		Tokens:      orchestrate.ReportTokens{Fresh: 250_000, CacheRead: 1_200_000, Output: 40_000},
		CacheHit:    0.83,
		HasCacheHit: true,
		Models: []orchestrate.ReportModel{
			{Name: "claude-opus-5-5", Tokens: 900_000, Cost: 1.2, HasCost: true},
			{Name: "gpt-mini", Tokens: 500_000, Cost: 0.3, HasCost: true},
		},
		Review:      &orchestrate.ReportReview{Approved: 2, Total: 2, Rounds: 2, Verify: "passed"},
		DocsChecked: 3,
		DocsUpdated: 1,
		Close:       "closed (docs/decisions/rate-limit-api.md)",
	}
}

func TestRenderRunReportShowsStatsReviewAndModels(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	RenderRunReport(&out, doneReport(), ".good-vibes/runs/r1/summary.md")

	text := ansi.Strip(out.String())
	assert.NotContains(t, out.String(), "\x1b", "a buffer is not a terminal, so no color codes")
	assert.Contains(t, text, "✓ rate-limit-api done")
	assert.Contains(t, text, "12m30s · $1.50 · 5/5 tasks · 2 phases · 7 checkpoints")
	assert.Contains(t, text, "✓ 2 of 2 approved · 2 rounds · verify passed")
	assert.Contains(t, text, "docs     3 checked · 1 updated")
	assert.Contains(t, text, "250k in · 1.2M cached (83% hit) · 40k out")
	assert.Contains(t, text, "closed (docs/decisions/rate-limit-api.md)")
	assert.Contains(t, text, ".good-vibes/runs/r1/summary.md")
	assert.Contains(t, text, "spend by model")
	assert.Contains(t, text, "$1.20")
	assert.Contains(t, text, "████████░░", "opus spent 80% of the total")
	assert.NotContains(t, text, "open issues")
}

func TestRenderRunReportDrawsTheHeaderRule(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	RenderRunReport(&out, doneReport(), "")

	lines := strings.Split(ansi.Strip(out.String()), "\n")
	require.GreaterOrEqual(t, len(lines), 3, "headline, stats, and the rule")
	assert.Equal(t, "✓ rate-limit-api done", lines[0])
	assert.Contains(t, lines[1], "12m30s")
	assert.Equal(t, "  "+strings.Repeat("─", reportRuleWidth), lines[2])
	assert.Equal(t, contentMaxWidth, lipgloss.Width(lines[2]), "the rule spans the reading width")
}

func TestRenderRunReportAlignsTheModelsTable(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	RenderRunReport(&out, doneReport(), "")

	lines := strings.Split(ansi.Strip(out.String()), "\n")
	header := lineContaining(lines, "MODEL")
	opus := lineContaining(lines, "claude-opus-5-5")
	mini := lineContaining(lines, "gpt-mini")
	require.NotEmpty(t, header, "the table names its columns")
	require.NotEmpty(t, opus)
	require.NotEmpty(t, mini)

	assert.Contains(t, header, "TOKENS")
	assert.Contains(t, header, "COST")
	assert.Contains(t, header, "SHARE")
	assert.Equal(
		t,
		strings.Index(opus, "900k")+len("900k"),
		strings.Index(mini, "500k")+len("500k"),
		"token cells are right-aligned",
	)
	assert.Equal(
		t,
		strings.Index(opus, "$1.20")+len("$1.20"),
		strings.Index(mini, "$0.30")+len("$0.30"),
		"cost cells are right-aligned",
	)
	assert.Equal(
		t,
		strings.Index(header, "SHARE"),
		strings.Index(opus, "█"),
		"the share bar starts under its header",
	)
}

func TestRenderRunReportShowsTheShipSection(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Ship = &orchestrate.ReportShip{
		Steps:        []string{"sign", "merge"},
		Synced:       true,
		BaseBranch:   "main",
		From:         "aaaaaaa1111",
		To:           "bbbbbbb2222",
		Resolved:     []string{"a.go"},
		Ran:          true,
		Commits:      3,
		Signed:       true,
		Merged:       "bbbbbbb2222",
		MergedBranch: "main",
	}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "sync     main aaaaaaa → bbbbbbb; resolved a.go")
	assert.Contains(t, text, "commits  3 commits, signed")
	assert.Contains(t, text, "ship     merged into main at bbbbbbb")
}

func TestRenderRunReportShowsPullRequestAndStop(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Outcome = "stopped"
	report.StopReason = "max rounds"
	report.PR = &orchestrate.PRState{Number: 12, URL: "https://example.test/pr/12", Draft: true}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "■ rate-limit-api stopped")
	assert.Contains(t, text, "stopped: max rounds")
	assert.Contains(t, text, "#12 https://example.test/pr/12 (draft)")
	assert.NotContains(t, text, "summary ", "no summary path, no summary row")
}

func TestRenderRunReportShowsBlockerRecovery(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Outcome = "stopped"
	report.StopReason = "reviewer-2 needs you: Which files?"
	report.Recovery = &orchestrate.ReportRecovery{
		Role:     "reviewer-2",
		Agent:    "reviewer-2-p1",
		Question: "Which files should this check cover?",
		Remedy:   "Answer with a path glob.",
		Next:     "Answer the reviewer, then resume.",
		Open:     "herdr agent focus reviewer-2-p1",
	}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "blocked  reviewer-2 in Herdr agent reviewer-2-p1")
	assert.Contains(t, text, "question Which files should this check cover?")
	assert.Contains(t, text, "remedy   Answer with a path glob.")
	assert.Contains(t, text, "next     Answer the reviewer, then resume.")
	assert.Contains(t, text, "open     herdr agent focus reviewer-2-p1")
}

func TestRenderRunReportShowsHoldRecovery(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Outcome = "stopped"
	report.Recovery = &orchestrate.ReportRecovery{
		Role:     "worker",
		Agent:    "worker-p1",
		Question: "Should this deploy to staging?",
		Heading:  "worker in Herdr agent worker-p1 needs you · waiting 2m, gives up at 12:30",
		Next:     "Open the agent; the run continues by itself.",
		Holding:  true,
	}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "holding  worker in Herdr agent worker-p1 needs you · waiting 2m, gives up at 12:30")
	assert.Contains(t, text, "question Should this deploy to staging?")
	assert.Contains(t, text, "next     Open the agent; the run continues by itself.")
	assert.NotContains(t, text, "blocked  ", "a live hold words its own heading")
}

func TestRenderRunReportCapsIssuesAndModels(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Review = &orchestrate.ReportReview{Approved: 0, Total: 1, Rounds: 3, Verify: "failed"}
	report.Models = nil
	for i := range 7 {
		report.Models = append(report.Models, orchestrate.ReportModel{Name: fmt.Sprintf("model-%d", i), Tokens: 100})
		report.Issues = append(report.Issues, fmt.Sprintf("issue %d\nwith a second line", i+1))
	}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "✗ 0 of 1 approved · 3 rounds · verify failed")
	assert.Contains(t, text, "open issues (7)")
	assert.Contains(t, text, "• issue 5 with a second line")
	assert.NotContains(t, text, "issue 6")
	assert.Equal(t, 2, strings.Count(text, "… and 2 more"), "issues and models each cap at five")
	assert.NotContains(t, text, "model-5")
	assert.Contains(t, text, "$—", "unpriced models show a dash")
}

func TestRenderRunReportShowsWhereTheTimeWent(t *testing.T) {
	t.Parallel()
	report := doneReport()
	report.Time = &orchestrate.TimeLedger{
		HasSplit: true,
		Buckets: []orchestrate.TimeBucket{
			{Label: "Worker model", DurationMS: 246_000, Share: 0.34},
			{Label: "Worker commands", DurationMS: 154_000, Share: 0.21},
			{Label: "Gate checks", DurationMS: 169_000, Share: 0.23},
			{Label: "Review", DurationMS: 87_000, Share: 0.12},
			{Label: "Other", DurationMS: 1_000, Share: 0},
		},
	}
	var out bytes.Buffer

	RenderRunReport(&out, report, "")

	text := out.String()
	assert.Contains(t, text, "where the time went")
	assert.Contains(t, text, "Worker model")
	assert.Contains(t, text, "4m6s")
	assert.Contains(t, text, "34%")
	assert.Contains(t, text, "███░░░░░░░", "the bar draws the share")
	assert.NotContains(t, text, "buckets overlap")

	report.Time.OverlapMS = 1_000
	out.Reset()
	RenderRunReport(&out, report, "")
	assert.Contains(t, out.String(), "buckets overlap because lanes ran in parallel")
}

func TestRenderRunReportWithoutAGateOrModels(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	RenderRunReport(&out, orchestrate.Report{Slug: "demo", Outcome: "done"}, "")

	text := out.String()
	assert.Contains(t, text, "review   none")
	assert.NotContains(t, text, "spend by model")
	assert.NotContains(t, text, "where the time went")
	assert.NotContains(t, text, "docs ")
}

func TestRenderNextStepsPrintsLabelCommandAndNote(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer

	RenderNextSteps(&out,
		NextStep{Label: "land", Command: "good-vibes commit demo --merge", Note: "merge it"},
		NextStep{Label: "pr", Command: "good-vibes pr demo"},
	)

	assert.Equal(
		t,
		"\n  land: good-vibes commit demo --merge  # merge it\n  pr:   good-vibes pr demo\n",
		out.String(),
		"labels share a column so the commands line up",
	)
}

// lineContaining returns the first line that holds text, or "" when no line
// does.
func lineContaining(lines []string, text string) string {
	for _, line := range lines {
		if strings.Contains(line, text) {
			return line
		}
	}
	return ""
}
