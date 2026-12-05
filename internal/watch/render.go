package watch

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// ANSI styles for the frame. Color is enabled only for a terminal.
const (
	styleReset  = "\x1b[0m"
	styleBold   = "\x1b[1m"
	styleDim    = "\x1b[2m"
	styleRed    = "\x1b[31m"
	styleGreen  = "\x1b[32m"
	styleYellow = "\x1b[33m"
)

// Render draws one frame from a run view and a log tail. It is pure: all data
// comes in, and color only adds escapes. Lines are fitted to width, so a frame
// never relies on the terminal wrapping it. Open is the agent-focus command to
// show under a blocked turn, or empty when the host has none.
func Render(view *runview.View, tail Tail, width int, color bool, open string) string {
	if view == nil || view.Run == nil {
		return ""
	}
	run := view.Run
	if width < 20 {
		width = 20
	}
	var b strings.Builder

	header := "good-vibes watch  " + view.Slug
	if badge := view.Ratings.Badges(); badge != "" {
		header += "  " + badge
	}
	b.WriteString(paint(color, styleBold, fit(header, width)))
	b.WriteByte('\n')
	b.WriteByte('\n')

	line(&b, width, "run", run.ID)
	line(&b, width, "mode", run.Profile)
	statusText := string(run.Status)
	if updated, err := time.Parse(time.RFC3339, run.Updated); err == nil {
		statusText += "  updated " + updated.Format("15:04:05")
	}
	linePaint(&b, width, "status", statusText, statusStyle(run.Status), color)
	line(&b, width, "branch", run.Branch)
	line(&b, width, "worktree", run.Worktree)

	b.WriteByte('\n')
	position := fmt.Sprintf("%d/%d", view.Position.Phase, len(view.Phases))
	if len(view.Phases) == 0 {
		position = strconv.Itoa(view.Position.Phase)
	}
	phaseLine := position + "  " + view.Position.PhaseName
	if badge := phaseRatings(view, view.Position.Phase).Badges(); badge != "" {
		phaseLine += "  " + badge
	}
	line(&b, width, "phase", phaseLine)
	task := fmt.Sprintf("%d/%d", view.TasksDone, view.TasksTotal)
	if view.TasksTotal == 0 {
		task = strconv.Itoa(view.TasksDone)
	}
	line(&b, width, "task", task+"  "+view.Position.TaskText)
	round := fmt.Sprintf("%d/%d", view.Position.Round, view.Position.MaxRounds)
	if run.VerifyFails > 0 {
		round += fmt.Sprintf("  verify %d/%d", run.VerifyFails, view.Position.MaxVerifyFails)
	}
	line(&b, width, "round", round)
	if phase := currentPhase(view); phase != nil && phase.Cadence != "" {
		hasReviewers := view.Final != nil && len(view.Final.Reviewers) > 0
		line(&b, width, "cadence", orchestrate.ReviewLabel(phase.Cadence, hasReviewers))
	}
	if run.Verify != "" || len(view.Checks) > 0 {
		value := run.Verify
		style := checkStyle(view.Checks)
		if len(view.Checks) > 0 {
			value = orchestrate.CheckLine(view.Checks, view.Now)
		} else if strings.HasPrefix(run.Verify, "failed") {
			style = styleRed
		}
		linePaint(&b, width, "verify", value, style, color)
		renderCheckFailures(&b, view.Checks, width, color)
	}
	line(&b, width, "checks", fmt.Sprintf("%d checkpoint(s)", len(run.Checkpoints)))
	if warning := view.Forecast.Summary(); warning != "" {
		linePaint(&b, width, "forecast", warning, styleYellow, color)
	}

	if lanes := runningLanes(view.Lanes); len(lanes) > 0 {
		renderLanes(&b, view, lanes, view.Now, width, color)
	}

	if run.StopReason != "" {
		b.WriteByte('\n')
		linePaint(&b, width, "stopped", run.StopReason, styleRed, color)
	}
	renderBlocker(&b, view, open, width, color)
	renderReview(&b, view.Review, width, color)
	renderFinalGate(&b, view.Final, view.Now, width, color)
	renderTail(&b, tail, width, color)
	return b.String()
}

// renderBlocker draws the blocked role, question, remedy, and the supported
// focus command. A live hold words its own heading and recovery and offers no
// resume, because the run continues by itself. An older run with only a
// pending role keeps that fallback.
func renderBlocker(b *strings.Builder, view *runview.View, open string, width int, color bool) {
	now := view.Now
	if now.IsZero() {
		now = time.Now()
	}
	if heading := view.HoldHeading(now); heading != "" {
		b.WriteByte('\n')
		linePaint(b, width, "blocked", heading, styleYellow, color)
		if blocker := view.Blocker; blocker != nil {
			if question := runview.OneLine(blocker.Question); question != "" {
				linePaint(b, width, "question", question, styleYellow, color)
			}
			if remedy := runview.OneLine(blocker.Remedy); remedy != "" {
				linePaint(b, width, "remedy", remedy, styleYellow, color)
			}
		}
		if action := view.HoldAction(now); action != "" {
			linePaint(b, width, "next", action, styleYellow, color)
		}
		if open != "" && view.Blocker != nil {
			linePaint(b, width, "open", open, styleYellow, color)
		}
		return
	}
	blocker := view.Blocker
	if blocker == nil {
		if view.Pending != "" {
			b.WriteByte('\n')
			linePaint(b, width, "blocked", view.Pending+" needs you; answer it, then resume", styleYellow, color)
		}
		return
	}
	b.WriteByte('\n')
	linePaint(b, width, "blocked", blocker.Summary()+" needs you", styleYellow, color)
	if question := runview.OneLine(blocker.Question); question != "" {
		linePaint(b, width, "question", question, styleYellow, color)
	}
	if remedy := runview.OneLine(blocker.Remedy); remedy != "" {
		linePaint(b, width, "remedy", remedy, styleYellow, color)
	}
	linePaint(b, width, "next", blocker.Next(), styleYellow, color)
	if open != "" {
		linePaint(b, width, "open", open, styleYellow, color)
	}
	if view.Slug != "" && view.Run != nil && view.Run.ID != "" {
		resume := fmt.Sprintf("good-vibes implement %s --run %s", view.Slug, view.Run.ID)
		linePaint(b, width, "resume", resume, styleYellow, color)
	}
}

// currentPhase returns the phase the run is working, or nil.
func currentPhase(view *runview.View) *runview.Phase {
	if view == nil || view.Run == nil {
		return nil
	}
	number := view.Position.Phase
	if number == 0 {
		number = view.Run.Phase
	}
	for i := range view.Phases {
		if view.Phases[i].Number == number {
			return &view.Phases[i]
		}
	}
	return nil
}

// phaseRatings returns one phase's complexity and risk ratings from the view.
func phaseRatings(view *runview.View, number int) change.Ratings {
	if view == nil {
		return change.Ratings{}
	}
	for _, phase := range view.Phases {
		if phase.Number == number {
			return change.Ratings{
				Complexity: phase.Complexity,
				Risk:       phase.Risk,
			}
		}
	}
	return change.Ratings{}
}

// renderFinalGate draws the whole-change gate and its newest verdict.
func renderFinalGate(
	b *strings.Builder,
	gate *runview.FinalGate,
	now time.Time,
	width int,
	color bool,
) {
	if gate == nil {
		return
	}
	b.WriteByte('\n')
	b.WriteString(paint(color, styleDim, "final gate"))
	b.WriteByte('\n')
	stage := gate.Stage
	if stage == "" {
		stage = "not started"
	}
	line(b, width, "stage", stage)
	if len(gate.Checks) > 0 {
		linePaint(b, width, "verify", orchestrate.CheckLine(gate.Checks, now), checkStyle(gate.Checks), color)
		renderCheckFailures(b, gate.Checks, width, color)
	}
	reviewers := make([]string, len(gate.Reviewers))
	for i, reviewer := range gate.Reviewers {
		reviewers[i] = reviewer.String()
	}
	value := strings.Join(reviewers, ", ")
	if value == "" {
		value = "none"
	}
	if gate.ReviewersFrom == orchestrate.FinalReviewersFromRun {
		value += " (from run)"
	}
	line(b, width, "reviewers", value)
	renderVerdict(b, "final verdict", gate.Review, width, color)
}

// renderLanes draws one row per lane still working.
func renderLanes(
	b *strings.Builder,
	view *runview.View,
	lanes []runview.Lane,
	now time.Time,
	width int,
	color bool,
) {
	b.WriteByte('\n')
	b.WriteString(paint(color, styleDim, "lanes"))
	b.WriteByte('\n')
	for _, lane := range lanes {
		position := fmt.Sprintf("phase %d", lane.Phase)
		if lane.PhaseName != "" {
			position = lane.PhaseName
		}
		if badge := phaseRatings(view, lane.Phase).Badges(); badge != "" {
			position += "  " + badge
		}
		task := fmt.Sprintf("task %d", lane.Task)
		if lane.TasksTotal > 0 {
			task = fmt.Sprintf("task %d/%d", lane.Task, lane.TasksTotal)
		}
		round := ""
		if lane.Round > 0 {
			round = fmt.Sprintf("  round %d/%d", lane.Round, lane.MaxRounds)
		}
		if lane.VerifyFails > 0 {
			round += fmt.Sprintf("  verify %d/%d", lane.VerifyFails, lane.MaxVerifyFails)
		}
		text := ""
		if lane.TaskText != "" {
			text = "  " + lane.TaskText
		}
		linePaint(b, width, fmt.Sprintf("lane %d", lane.Number),
			position+"  "+task+round+text, styleYellow, color)
		if len(lane.Checks) > 0 {
			linePaint(b, width, "verify", orchestrate.CheckLine(lane.Checks, now),
				checkStyle(lane.Checks), color)
			renderCheckFailures(b, lane.Checks, width, color)
		}
	}
}

// checkTailLines is how many lines of a failed check the frame shows.
const checkTailLines = 8

// checkStyle picks a color for a check line. A failure makes the line red, a
// running check makes it yellow, and anything else is green.
func checkStyle(checks []orchestrate.CheckState) string {
	style := styleGreen
	for _, check := range checks {
		switch check.State {
		case orchestrate.CheckFailed:
			return styleRed
		case orchestrate.CheckRunning:
			style = styleYellow
		}
	}
	return style
}

// renderCheckFailures draws each failed check's name, log path, and the last
// lines of its output, so a person sees what broke without opening the log.
func renderCheckFailures(b *strings.Builder, checks []orchestrate.CheckState, width int, color bool) {
	for _, check := range checks {
		if check.State != orchestrate.CheckFailed {
			continue
		}
		header := check.Name + " failed"
		if check.Log != "" {
			header += " · " + check.Log
		}
		b.WriteString(paint(color, styleRed, fit("  "+header, width)))
		b.WriteByte('\n')
		tail := strings.TrimRight(check.Tail, "\n")
		if strings.TrimSpace(tail) == "" {
			continue
		}
		lines := strings.Split(tail, "\n")
		if len(lines) > checkTailLines {
			lines = lines[len(lines)-checkTailLines:]
		}
		for _, entry := range lines {
			b.WriteString(fit("    "+entry, width))
			b.WriteByte('\n')
		}
	}
}

// renderReview draws the newest phase or task verdict.
func renderReview(b *strings.Builder, review *runview.Review, width int, color bool) {
	if review == nil {
		return
	}
	b.WriteByte('\n')
	renderVerdictBody(b, "review", review, width, color)
}

// renderVerdict draws a labeled verdict without a leading blank line.
func renderVerdict(b *strings.Builder, label string, review *runview.Review, width int, color bool) {
	if review == nil {
		return
	}
	renderVerdictBody(b, label, review, width, color)
}

// renderVerdictBody writes one review file, verdict, and findings.
func renderVerdictBody(b *strings.Builder, label string, review *runview.Review, width int, color bool) {
	line(b, width, label, review.File)
	if review.Broken {
		linePaint(b, width, "verdict", "unreadable", styleYellow, color)
		return
	}
	verdict := "approved"
	style := styleGreen
	if !review.Approved {
		verdict = "changes"
		style = styleRed
	}
	if review.Reviewer != "" {
		verdict += "  by " + review.Reviewer
	}
	linePaint(b, width, "verdict", verdict, style, color)
	if review.Intent != "" {
		line(b, width, "intent", review.Intent)
	}
	for i, good := range review.Good {
		label := "good"
		if i > 0 {
			label = ""
		}
		line(b, width, label, "- "+good)
	}
	if review.Issues > 0 {
		line(b, width, "issues", fmt.Sprintf("%d issue(s)", review.Issues))
	}
}

// renderTail draws the transcript tail.
func renderTail(b *strings.Builder, tail Tail, width int, color bool) {
	b.WriteByte('\n')
	logTitle := "log"
	if tail.Name != "" {
		logTitle = "log  " + tail.Name
	}
	b.WriteString(paint(color, styleDim, fit(logTitle, width)))
	b.WriteByte('\n')
	if len(tail.Lines) == 0 {
		b.WriteString(paint(color, styleDim, "  (no output yet)"))
		b.WriteByte('\n')
	}
	for _, entry := range tail.Lines {
		b.WriteString(fit("  "+entry, width))
		b.WriteByte('\n')
	}
}

// RenderError draws a failed load as one line. A watcher keeps the line on
// screen and tries again on its next tick, so a brief write race never closes
// the pane.
func RenderError(err error, width int) string {
	return fit("good-vibes watch  error: "+err.Error(), max(width, 20))
}

// runningLanes returns the lanes still working, in design order.
func runningLanes(lanes []runview.Lane) []runview.Lane {
	var running []runview.Lane
	for _, lane := range lanes {
		if lane.Status == orchestrate.LaneRunning {
			running = append(running, lane)
		}
	}
	return running
}

// line writes a dim label and a value on one fitted line.
func line(b *strings.Builder, width int, label, value string) {
	label = padLabel(label)
	b.WriteString(fit(label+value, width))
	b.WriteByte('\n')
}

// linePaint writes a dim label and a colored value. The value is fitted before
// the escape codes are added, so the visible width stays inside the frame.
func linePaint(b *strings.Builder, width int, label, value, style string, color bool) {
	label = padLabel(label)
	room := max(width-len([]rune(label)), 1)
	b.WriteString(label)
	b.WriteString(paint(color, style, fit(value, room)))
	b.WriteByte('\n')
}

// padLabel aligns labels in a fixed column.
func padLabel(label string) string {
	for len([]rune(label)) < 9 {
		label += " "
	}
	return label + " "
}

// statusStyle picks a color for a run status.
func statusStyle(status orchestrate.Status) string {
	switch status {
	case orchestrate.Done:
		return styleGreen
	case orchestrate.Stopped:
		return styleRed
	default:
		return styleYellow
	}
}

// paint wraps text in a style when color is on.
func paint(color bool, style, text string) string {
	if !color || text == "" {
		return text
	}
	return style + text + styleReset
}

// fit truncates or pads nothing: it only cuts a line to width runes and marks
// the cut with an ellipsis.
func fit(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	if width <= 1 {
		return string(runes[:width])
	}
	return string(runes[:width-1]) + "…"
}
