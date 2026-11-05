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
// never relies on the terminal wrapping it.
func Render(view *runview.View, tail Tail, width int, color bool) string {
	if view == nil || view.Run == nil {
		return ""
	}
	run := view.Run
	if width < 20 {
		width = 20
	}
	var b strings.Builder

	header := "good-vibes watch  " + view.Slug
	if badge := view.Effort.Badge(); badge != "" {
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
	if badge := phaseEffort(view, view.Position.Phase).Badge(); badge != "" {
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
	if run.Verify != "" {
		verifyStyle := styleGreen
		if strings.HasPrefix(run.Verify, "failed") {
			verifyStyle = styleRed
		}
		linePaint(&b, width, "verify", run.Verify, verifyStyle, color)
	}
	line(&b, width, "checks", fmt.Sprintf("%d checkpoint(s)", len(run.Checkpoints)))

	if lanes := runningLanes(view.Lanes); len(lanes) > 0 {
		renderLanes(&b, view, lanes, width, color)
	}

	if run.StopReason != "" {
		b.WriteByte('\n')
		linePaint(&b, width, "stopped", run.StopReason, styleRed, color)
	}
	if view.Pending != "" {
		b.WriteByte('\n')
		linePaint(&b, width, "blocked", view.Pending+" needs you; answer it, then resume", styleYellow, color)
	}
	renderReview(&b, view.Review, width, color)
	renderFinalGate(&b, view.Final, width, color)
	renderNits(&b, run.Nits, width, color)
	renderTail(&b, tail, width, color)
	return b.String()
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

// phaseEffort returns one phase's effective rating from the view.
func phaseEffort(view *runview.View, number int) change.Effort {
	if view == nil {
		return ""
	}
	for _, phase := range view.Phases {
		if phase.Number == number {
			return phase.Effort
		}
	}
	return ""
}

// renderFinalGate draws the whole-change gate and its newest verdict.
func renderFinalGate(b *strings.Builder, gate *runview.FinalGate, width int, color bool) {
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
func renderLanes(b *strings.Builder, view *runview.View, lanes []runview.Lane, width int, color bool) {
	b.WriteByte('\n')
	b.WriteString(paint(color, styleDim, "lanes"))
	b.WriteByte('\n')
	for _, lane := range lanes {
		position := fmt.Sprintf("phase %d", lane.Phase)
		if lane.PhaseName != "" {
			position = lane.PhaseName
		}
		if badge := phaseEffort(view, lane.Phase).Badge(); badge != "" {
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
	if review.Blockers > 0 || review.Nits > 0 {
		line(b, width, "findings",
			fmt.Sprintf("%d blocker(s), %d nit(s)", review.Blockers, review.Nits))
	}
}

// renderNits draws the reviewer notes saved for the handoff, up to five.
func renderNits(b *strings.Builder, nits []string, width int, color bool) {
	if len(nits) == 0 {
		return
	}
	b.WriteByte('\n')
	b.WriteString(paint(color, styleDim, "nits"))
	b.WriteByte('\n')
	for i, nit := range nits {
		if i == 5 {
			fmt.Fprintf(b, "  ... %d more\n", len(nits)-5)
			break
		}
		b.WriteString(fit("  - "+nit, width))
		b.WriteByte('\n')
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
