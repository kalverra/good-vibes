package watch

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/kalverra/good-vibes/internal/orchestrate"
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

// Render draws one frame from a snapshot. It is pure: all data comes in the
// snapshot, and color only adds escapes. Lines are fitted to width, so a frame
// never relies on the terminal wrapping it.
func Render(s *Snapshot, width int, color bool) string {
	if s == nil {
		return ""
	}
	if width < 20 {
		width = 20
	}
	var b strings.Builder

	header := "good-vibes watch  " + s.Change
	b.WriteString(paint(color, styleBold, fit(header, width)))
	b.WriteByte('\n')
	b.WriteByte('\n')

	line(&b, width, "run", s.RunID)
	line(&b, width, "mode", s.Mode)
	statusText := string(s.Status)
	if !s.Updated.IsZero() {
		statusText += "  updated " + s.Updated.Format("15:04:05")
	}
	linePaint(&b, width, "status", statusText, statusStyle(s.Status), color)
	line(&b, width, "branch", s.Branch)
	line(&b, width, "worktree", s.Worktree)

	b.WriteByte('\n')
	position := fmt.Sprintf("%d/%d", s.Phase, s.PhasesTotal)
	if s.PhasesTotal == 0 {
		position = strconv.Itoa(s.Phase)
	}
	line(&b, width, "phase", position+"  "+s.PhaseName)
	task := fmt.Sprintf("%d/%d", s.TasksDone, s.TasksTotal)
	if s.TasksTotal == 0 {
		task = strconv.Itoa(s.TasksDone)
	}
	line(&b, width, "task", task+"  "+s.TaskText)
	round := fmt.Sprintf("%d/%d", s.Round, s.MaxRounds)
	if s.VerifyFails > 0 {
		round += fmt.Sprintf("  verify %d/%d", s.VerifyFails, s.MaxVerifyFails)
	}
	line(&b, width, "round", round)
	if s.Verify != "" {
		verifyStyle := styleGreen
		if strings.HasPrefix(s.Verify, "failed") {
			verifyStyle = styleRed
		}
		linePaint(&b, width, "verify", s.Verify, verifyStyle, color)
	}
	line(&b, width, "checks", fmt.Sprintf("%d checkpoint(s)", s.Checkpoints))

	if lanes := runningLanes(s.Lanes); len(lanes) > 0 {
		b.WriteByte('\n')
		b.WriteString(paint(color, styleDim, "lanes"))
		b.WriteByte('\n')
		for _, lane := range lanes {
			position := fmt.Sprintf("phase %d", lane.Phase)
			if lane.PhaseName != "" {
				position = lane.PhaseName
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
			linePaint(&b, width, fmt.Sprintf("lane %d", lane.Number),
				position+"  "+task+round+text, styleYellow, color)
		}
	}

	if s.StopReason != "" {
		b.WriteByte('\n')
		linePaint(&b, width, "stopped", s.StopReason, styleRed, color)
	}
	if s.Pending != "" {
		b.WriteByte('\n')
		linePaint(&b, width, "blocked", s.Pending+" needs you; answer it, then resume", styleYellow, color)
	}
	if s.Review != nil {
		b.WriteByte('\n')
		line(&b, width, "review", s.Review.File)
		if s.Review.Broken {
			linePaint(&b, width, "verdict", "unreadable", styleYellow, color)
		} else {
			verdict := "approved"
			style := styleGreen
			if !s.Review.Approved {
				verdict = "changes"
				style = styleRed
			}
			if s.Review.Reviewer != "" {
				verdict += "  by " + s.Review.Reviewer
			}
			linePaint(&b, width, "verdict", verdict, style, color)
			if s.Review.Blockers > 0 || s.Review.Nits > 0 {
				line(&b, width, "findings",
					fmt.Sprintf("%d blocker(s), %d nit(s)", s.Review.Blockers, s.Review.Nits))
			}
		}
	}
	if len(s.Nits) > 0 {
		b.WriteByte('\n')
		b.WriteString(paint(color, styleDim, "nits"))
		b.WriteByte('\n')
		for i, nit := range s.Nits {
			if i == 5 {
				fmt.Fprintf(&b, "  ... %d more\n", len(s.Nits)-5)
				break
			}
			b.WriteString(fit("  - "+nit, width))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	logTitle := "log"
	if s.LogName != "" {
		logTitle = "log  " + s.LogName
	}
	b.WriteString(paint(color, styleDim, fit(logTitle, width)))
	b.WriteByte('\n')
	if len(s.Log) == 0 {
		b.WriteString(paint(color, styleDim, "  (no output yet)"))
		b.WriteByte('\n')
	}
	for _, entry := range s.Log {
		b.WriteString(fit("  "+entry, width))
		b.WriteByte('\n')
	}
	return b.String()
}

// runningLanes returns the lanes still working, in design order.
func runningLanes(lanes []Lane) []Lane {
	var running []Lane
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
