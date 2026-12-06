package tui

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// Limits that keep the end-of-run report short. The summary file keeps every
// issue and every model. The report is a single column, so it shares the
// reading width of the other terminal surfaces.
const (
	reportIssueLimit   = 5
	reportModelLimit   = 5
	reportBarCells     = 10
	reportLabelWidth   = 8
	reportModelNameMax = 40
	reportRuleWidth    = contentMaxWidth - 2
	reportIssueWidth   = contentMaxWidth - 6
)

// NextStep is one command a person can run after a run ends.
type NextStep struct {
	// Label names the step, such as land or pr. It prints with a colon.
	Label string
	// Command is the command line to run.
	Command string
	// Note says what the command does. It may be empty.
	Note string
}

// RenderRunReport draws the end-of-run report: the outcome and stats, how the
// final review went, tokens, spend per model, open issues, and where the full
// summary lives. It writes through lipgloss, so a pipe, NO_COLOR, or a dumb
// terminal gets the same lines without color.
func RenderRunReport(w io.Writer, r orchestrate.Report, details string) {
	var lines []string
	lines = append(lines, reportHeadline(r), reportStats(r))
	if r.Stopped() && r.StopReason != "" {
		lines = append(lines, "  "+warnStyle.Render("stopped: "+r.StopReason))
	}
	if r.Recovery != nil {
		lines = append(lines, reportRecovery(r.Recovery)...)
	}
	lines = append(lines, reportRule())
	lines = append(lines, "")
	lines = append(lines, reportRows(r, details)...)
	lines = append(lines, reportTime(r)...)
	lines = append(lines, reportModels(r)...)
	lines = append(lines, reportIssues(r)...)
	_, _ = lipgloss.Fprint(w, strings.Join(lines, "\n")+"\n")
}

// reportRule is the muted divider under the report header. The two-space
// indent matches the report body so the rule lines up with the rows.
func reportRule() string {
	return "  " + subtleStyle.Render(strings.Repeat("─", reportRuleWidth))
}

// RenderNextSteps prints the commands a person can run next, one per line,
// after a blank line that sets them apart from what came before. Labels are
// padded so every command starts in the same column.
func RenderNextSteps(w io.Writer, steps ...NextStep) {
	labelWidth := 0
	for _, step := range steps {
		labelWidth = max(labelWidth, lipgloss.Width(step.Label)+1)
	}

	var b strings.Builder
	b.WriteString("\n")
	for _, step := range steps {
		label := padRight(step.Label+":", labelWidth)
		b.WriteString("  ")
		b.WriteString(hintKeyStyle.Render(label))
		b.WriteString(" ")
		b.WriteString(activeTextStyle.Render(step.Command))
		if step.Note != "" {
			b.WriteString("  " + subtleStyle.Render("# "+step.Note))
		}
		b.WriteString("\n")
	}
	_, _ = lipgloss.Fprint(w, b.String())
}

// reportHeadline is the outcome line: a mark, the change, and its status.
func reportHeadline(r orchestrate.Report) string {
	if r.Stopped() {
		return failStyle.Bold(true).Render("■") + " " + titleStyle.Render(r.Slug) + " " + failStyle.Render(r.Outcome)
	}
	return okStyle.Bold(true).Render("✓") + " " + titleStyle.Render(r.Slug) + " " + okStyle.Render(r.Outcome)
}

// reportStats is the one-line count of time, spend, tasks, phases, and
// checkpoints. It stays muted so the outcome and the sections below carry the
// report's emphasis.
func reportStats(r orchestrate.Report) string {
	tasks := fmt.Sprintf("%d/%d", r.TasksDone, r.TasksTotal)
	parts := []string{
		reportDuration(r.Duration),
		reportCost(r.Cost, r.HasCost),
		tasks + " tasks",
		strconv.Itoa(r.Phases) + reportPlural(r.Phases, " phase", " phases"),
		strconv.Itoa(r.Checkpoints) + reportPlural(r.Checkpoints, " checkpoint", " checkpoints"),
	}
	return "  " + subtleStyle.Render(strings.Join(parts, " · "))
}

// reportRecovery renders the blocked role, its question and remedy, and the
// next action. A closed question or remedy is left out, but the role and next
// step always show.
func reportRecovery(recovery *orchestrate.ReportRecovery) []string {
	row := func(label, text string) string {
		return "  " + labelStyle.Width(reportLabelWidth).Render(label) + " " + text
	}
	lines := make([]string, 0, 5)
	blocked := runview.RoleSummary(recovery.Role, recovery.Agent)
	if recovery.Heading != "" {
		blocked = recovery.Heading
	}
	label := "blocked"
	if recovery.Holding {
		label = "holding"
	}
	lines = append(lines, row(label, warnStyle.Render(blocked)))
	if question := runview.OneLine(recovery.Question); question != "" {
		lines = append(lines, row("question", question))
	}
	if remedy := runview.OneLine(recovery.Remedy); remedy != "" {
		lines = append(lines, row("remedy", remedy))
	}
	if recovery.Next != "" {
		lines = append(lines, row("next", recovery.Next))
	}
	if recovery.Open != "" {
		lines = append(lines, row("open", subtleStyle.Render(recovery.Open)))
	}
	return lines
}

// reportRows are the labeled facts: final review, docs, tokens, close state,
// pull request, and the summary path. A row with nothing to say is left out.
func reportRows(r orchestrate.Report, details string) []string {
	var rows []string
	row := func(label, text string) {
		rows = append(rows, "  "+labelStyle.Width(reportLabelWidth).Render(label)+" "+text)
	}
	row("review", reportReview(r))
	if r.DocsChecked > 0 {
		row("docs", fmt.Sprintf("%d checked · %d updated", r.DocsChecked, r.DocsUpdated))
	}
	row("tokens", reportTokens(r))
	if r.Closeout != "" {
		row("closeout", warnStyle.Render(r.Closeout))
	}
	if r.Close != "" {
		row("close", r.Close)
	}
	if r.Ship != nil {
		row("sync", r.Ship.SyncLine())
		if line := r.Ship.CommitsLine(); line != "" {
			row("commits", line)
		}
		if line := r.Ship.ResultLine(); line != "" {
			row("ship", line)
		}
	}
	if r.PR != nil {
		pr := fmt.Sprintf("#%d %s", r.PR.Number, r.PR.URL)
		if r.PR.Draft {
			pr += " " + subtleStyle.Render("(draft)")
		}
		row("pr", pr)
	}
	if details != "" {
		row("summary", subtleStyle.Render(details))
	}
	return rows
}

// reportReview renders the final review verdicts, rounds, and verify result.
func reportReview(r orchestrate.Report) string {
	review := r.Review
	if review == nil {
		return subtleStyle.Render("none")
	}
	count := fmt.Sprintf("%d of %d approved", review.Approved, review.Total)
	mark := okStyle.Render("✓ " + count)
	if review.Approved < review.Total {
		mark = failStyle.Render("✗ " + count)
	}
	rounds := fmt.Sprintf("%d%s", review.Rounds, reportPlural(review.Rounds, " round", " rounds"))
	verify := subtleStyle.Render("verify " + review.Verify)
	switch review.Verify {
	case "passed":
		verify = okStyle.Render("verify passed")
	case "failed":
		verify = failStyle.Render("verify failed")
	}
	return strings.Join([]string{mark, rounds, verify}, subtleStyle.Render(" · "))
}

// reportTokens renders fresh input, cache reads with the hit rate, and output.
func reportTokens(r orchestrate.Report) string {
	cache := formatTokens(r.Tokens.CacheRead) + " cached"
	if r.HasCacheHit {
		cache += fmt.Sprintf(" (%.0f%% hit)", r.CacheHit*100)
	}
	parts := []string{
		formatTokens(r.Tokens.Fresh) + " in",
		cache,
		formatTokens(r.Tokens.Output) + " out",
	}
	return strings.Join(parts, subtleStyle.Render(" · "))
}

// reportTime draws where the run's active time went, with each bucket's time
// and share of the run. It writes nothing when the run recorded no ledger.
func reportTime(r orchestrate.Report) []string {
	if r.Time == nil || len(r.Time.Buckets) == 0 {
		return nil
	}
	labelWidth, durationWidth := 0, 0
	for _, bucket := range r.Time.Buckets {
		labelWidth = max(labelWidth, len(bucket.Label))
		durationWidth = max(durationWidth, len(reportDuration(time.Duration(bucket.DurationMS)*time.Millisecond)))
	}
	lines := []string{"", "  " + subtleStyle.Render("where the time went")}
	for _, bucket := range r.Time.Buckets {
		lines = append(lines, fmt.Sprintf("    %-*s  %s  %s  %s",
			labelWidth,
			bucket.Label,
			subtleStyle.Render(fmt.Sprintf("%*s",
				durationWidth,
				reportDuration(time.Duration(bucket.DurationMS)*time.Millisecond),
			)),
			subtleStyle.Render(fmt.Sprintf("%3.0f%%", bucket.Share*100)),
			reportBar(bucket.Share),
		))
	}
	if r.Time.OverlapMS > 0 {
		lines = append(lines, "    "+subtleStyle.Render("buckets overlap because lanes ran in parallel"))
	}
	return lines
}

// reportModels draws spend per model as an aligned table with a bar for each
// model's share. The share is by cost when every model reported one, and by
// tokens otherwise.
func reportModels(r orchestrate.Report) []string {
	if len(r.Models) == 0 {
		return nil
	}
	shown := r.Models
	if len(shown) > reportModelLimit {
		shown = shown[:reportModelLimit]
	}
	byCost := true
	var total float64
	var totalTokens int
	for _, model := range r.Models {
		byCost = byCost && model.HasCost
		total += model.Cost
		totalTokens += model.Tokens
	}
	byCost = byCost && total > 0

	nameWidth := lipgloss.Width("MODEL")
	tokenWidth := lipgloss.Width("TOKENS")
	costWidth := lipgloss.Width("COST")
	for _, model := range shown {
		nameWidth = max(nameWidth, lipgloss.Width(styledModelName(model.Name, "")))
		tokenWidth = max(tokenWidth, len(formatTokens(model.Tokens)))
		costWidth = max(costWidth, len(reportCost(model.Cost, model.HasCost)))
	}
	nameWidth = min(nameWidth, reportModelNameMax)

	lines := []string{"", "  " + subtleStyle.Render("spend by model")}
	lines = append(lines, "    "+
		padCell(subtleStyle.Render("MODEL"), nameWidth)+"  "+
		subtleStyle.Render(fmt.Sprintf("%*s", tokenWidth, "TOKENS"))+"  "+
		subtleStyle.Render(fmt.Sprintf("%*s", costWidth, "COST"))+"  "+
		subtleStyle.Render("SHARE"))
	for _, model := range shown {
		share := 0.0
		switch {
		case byCost:
			share = model.Cost / total
		case totalTokens > 0:
			share = float64(model.Tokens) / float64(totalTokens)
		}
		name := padCell(fit(styledModelName(model.Name, ""), nameWidth), nameWidth)
		lines = append(lines, "    "+
			name+"  "+
			subtleStyle.Render(fmt.Sprintf("%*s", tokenWidth, formatTokens(model.Tokens)))+"  "+
			valueStyle.Render(fmt.Sprintf("%*s", costWidth, reportCost(model.Cost, model.HasCost)))+"  "+
			reportBar(share))
	}
	if more := len(r.Models) - len(shown); more > 0 {
		lines = append(lines, "    "+subtleStyle.Render(fmt.Sprintf("… and %d more", more)))
	}
	return lines
}

// reportBar draws a share as filled and empty cells.
func reportBar(share float64) string {
	filled := int(share*reportBarCells + 0.5)
	filled = min(max(filled, 0), reportBarCells)
	return barStyle.Render(strings.Repeat("█", filled)) +
		lipgloss.NewStyle().Foreground(colorLine).Render(strings.Repeat("░", reportBarCells-filled))
}

// reportIssues lists the open issues, one line each, capped so a bad run stays
// short.
func reportIssues(r orchestrate.Report) []string {
	if len(r.Issues) == 0 {
		return nil
	}
	lines := []string{"", "  " + warnStyle.Bold(true).Render(fmt.Sprintf("open issues (%d)", len(r.Issues)))}
	for i, issue := range r.Issues {
		if i == reportIssueLimit {
			more := fmt.Sprintf("… and %d more", len(r.Issues)-reportIssueLimit)
			lines = append(lines, "    "+subtleStyle.Render(more))
			break
		}
		oneLine := runview.OneLine(issue)
		lines = append(lines, "    "+warnStyle.Render("•")+" "+ansi.Truncate(oneLine, reportIssueWidth, "…"))
	}
	return lines
}

// reportCost renders spend, or a dash when no harness reported any.
func reportCost(cost float64, hasCost bool) string {
	if !hasCost {
		return "$—"
	}
	return formatPlanCost(cost)
}

// reportDuration renders a run duration the way the dashboard does.
func reportDuration(d time.Duration) string {
	d = max(d, 0).Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d/time.Minute), int((d%time.Minute)/time.Second))
	default:
		return fmt.Sprintf("%dh%dm", int(d/time.Hour), int((d%time.Hour)/time.Minute))
	}
}

// reportPlural picks the singular or plural noun for a count.
func reportPlural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
