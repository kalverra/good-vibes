package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// render draws the dashboard frame.
func (m *dashModel) render() string {
	width := m.width
	if width <= 0 {
		width = 100
	}
	if width < 40 {
		width = 40
	}

	var b strings.Builder
	b.WriteString(m.renderHeader(width))
	b.WriteByte('\n')
	b.WriteString(m.renderPipeline(width))
	b.WriteString("\n\n")
	b.WriteString(m.renderAgents(width))
	b.WriteString("\n")
	b.WriteString(m.renderActivity(width))
	b.WriteString("\n")
	b.WriteString(m.renderFooter(width))
	return b.String()
}

// renderHeader draws the title and current position.
func (m *dashModel) renderHeader(width int) string {
	left := titleStyle.Render("good-vibes implement") + "  " + valueStyle.Render(m.change)
	right := subtleStyle.Render(m.mode)
	if right != "" {
		pad := width - lipgloss.Width(left) - lipgloss.Width(right)
		if pad > 1 {
			left += strings.Repeat(" ", pad) + right
		}
	}
	line := lipgloss.NewStyle().MaxWidth(width).Render(left)

	phase := ""
	if m.phase > 0 {
		phase = PhaseLabel(m.phase, m.phaseName)
	}
	position := fmt.Sprintf("task %d  round %d/%d", m.task, m.round, m.maxRounds)
	if m.taskText != "" {
		position += "  " + m.taskText
	}
	elapsed := m.now().Sub(m.started).Round(time.Second)
	if m.finished {
		elapsed = time.Duration(0)
	}
	meta := subtleStyle.Render(strings.Join(nonEmpty(phase, position), "  ·  "))
	if !m.finished {
		meta += subtleStyle.Render("  ·  " + elapsed.String())
	}
	return line + "\n" + lipgloss.NewStyle().MaxWidth(width).Render(meta)
}

// renderPipeline draws the worker to approved handoff line.
func (m *dashModel) renderPipeline(width int) string {
	chips := []string{
		m.chip("worker", m.stageState(stageWorker), "◉"),
		m.chip("verify", m.verifyState(), "✓"),
		m.chip("reviewers", m.reviewState(), "◉"),
		m.chip("approved", m.approvedState(), "★"),
	}
	var b strings.Builder
	for i, chip := range chips {
		if i > 0 {
			b.WriteString(m.connector(i - 1))
		}
		b.WriteString(chip)
	}
	line := b.String()
	if lipgloss.Width(line) > width {
		line = lipgloss.NewStyle().MaxWidth(width).Render(line)
	}
	return line
}

// connector draws one pipeline arrow, animating when a packet is passing.
func (m *dashModel) connector(index int) string {
	base := subtleStyle.Render(" ──▶ ")
	if m.passing != index {
		return base
	}
	frames := []string{" ◆──▶ ", " ─◆─▶ ", " ──◆▶ ", " ──▶◆ "}
	frame := int(m.now().Sub(m.passingAt)/(120*time.Millisecond)) % len(frames)
	return barStyle.Render(frames[frame])
}

// chip renders one pipeline stage.
func (m *dashModel) chip(label string, state chipState, icon string) string {
	switch state {
	case chipActive:
		icon = spinnerFrame(m.frame)
		return selectedStyle.Render(icon + " " + label)
	case chipDone:
		return okStyle.Render("✓ " + label)
	case chipFailed:
		return failStyle.Render("✗ " + label)
	case chipWaiting:
		return warnStyle.Render(icon + " " + label)
	default:
		return subtleStyle.Render("○ " + label)
	}
}

// chipState is how a stage looks.
type chipState int

const (
	chipPending chipState = iota
	chipActive
	chipDone
	chipFailed
	chipWaiting
)

// stageState maps the current stage to the worker/approved chip.
func (m *dashModel) stageState(target stage) chipState {
	if m.stopped {
		return chipFailed
	}
	switch {
	case m.stage == target:
		return chipActive
	case m.stage > target:
		return chipDone
	default:
		return chipPending
	}
}

// verifyState maps the verify result to its chip.
func (m *dashModel) verifyState() chipState {
	if m.stopped {
		return chipFailed
	}
	if strings.HasPrefix(m.verify, "failed") {
		return chipFailed
	}
	if m.verify == "running" {
		return chipWaiting
	}
	if m.verify == "passed" || m.stage > stageVerify {
		return chipDone
	}
	if m.stage == stageVerify {
		return chipActive
	}
	return chipPending
}

// reviewState maps the reviewer results to their chip.
func (m *dashModel) reviewState() chipState {
	if m.stopped {
		return chipFailed
	}
	if len(m.agents) < 2 {
		if m.stage >= stageReview {
			return chipDone
		}
		return chipPending
	}
	working := false
	failed := false
	for _, agent := range m.agents[1:] {
		switch agent.state {
		case orchestrate.AgentWorking:
			working = true
		case orchestrate.AgentFailed:
			failed = true
		}
	}
	switch {
	case failed:
		return chipFailed
	case working || m.stage == stageReview:
		return chipActive
	case m.stage > stageReview:
		return chipDone
	default:
		return chipPending
	}
}

// approvedState maps the approved chip.
func (m *dashModel) approvedState() chipState {
	if m.stopped {
		return chipFailed
	}
	if m.stage >= stageApproved {
		return chipDone
	}
	return chipPending
}

// renderAgents draws one card per worker and reviewer.
func (m *dashModel) renderAgents(width int) string {
	if len(m.agents) == 0 {
		return ""
	}
	maxCards := 4
	agents := m.agents
	extra := 0
	if len(agents) > maxCards {
		extra = len(agents) - maxCards + 1
		agents = agents[:maxCards-1]
	}
	cardWidth := (width - 2*(len(agents)-1)) / max(len(agents), 1)
	cardWidth = min(max(cardWidth, 18), 44)
	cards := make([]string, 0, len(agents)+1)
	for _, agent := range agents {
		cards = append(cards, m.renderCard(agent, cardWidth))
	}
	if extra > 0 {
		cards = append(cards, idleStyle.Width(cardWidth).Render(
			subtleStyle.Render(fmt.Sprintf("+%d more", extra)),
		))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, cards...)
}

// renderCard draws one agent.
func (m *dashModel) renderCard(agent agentCard, width int) string {
	style := idleStyle
	if agent.state == orchestrate.AgentWorking {
		style = focusStyle
	}
	name := RoleLabel(agent.role)
	if len(m.agents) > 1 {
		if agent.index == 0 {
			name = "worker · " + name
		} else {
			name = fmt.Sprintf("reviewer %d · %s", agent.index, name)
		}
	}
	status := m.agentStatus(agent)
	body := labelStyle.Render(fit(name, width-4)) + "\n" + status
	if agent.detail != "" {
		body += "\n" + subtleStyle.Render(fit(agent.detail, width-4))
	}
	if agent.blockers > 0 || agent.nits > 0 {
		body += "\n" + subtleStyle.Render(fmt.Sprintf("%d blocker(s) · %d nit(s)", agent.blockers, agent.nits))
	}
	return style.Width(width).Render(body)
}

// agentStatus renders the spinner and state for one agent.
func (m *dashModel) agentStatus(agent agentCard) string {
	switch agent.state {
	case orchestrate.AgentWorking:
		elapsed := m.now().Sub(agent.started).Round(time.Second)
		return selectedStyle.Render(spinnerFrame(m.frame)+" working ") + subtleStyle.Render(elapsed.String())
	case orchestrate.AgentPassed:
		return okStyle.Render("✓ passed")
	case orchestrate.AgentFailed:
		return failStyle.Render("✗ changes requested")
	case orchestrate.AgentBlocked:
		return warnStyle.Render("! blocked · needs you")
	default:
		return subtleStyle.Render("○ waiting")
	}
}

// renderActivity draws the tail of runner and harness output.
func (m *dashModel) renderActivity(width int) string {
	limit := 6
	if m.height > 0 {
		limit = max(m.height-18, 3)
		limit = min(limit, 10)
	}
	lines := m.logs
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	var b strings.Builder
	b.WriteString(subtleStyle.Render("activity"))
	b.WriteByte('\n')
	if len(lines) == 0 {
		b.WriteString(subtleStyle.Render("  waiting for the first turn"))
		b.WriteByte('\n')
		return b.String()
	}
	for _, line := range lines {
		prefix := subtleStyle.Render(line.at.Format("15:04:05") + " ")
		tag := labelStyle.Render(fit(line.role, 10))
		text := subtleStyle.Render(fit(line.text, width-18))
		b.WriteString(prefix + tag + " " + text)
		b.WriteByte('\n')
	}
	return b.String()
}

// renderFooter draws the keys and the stop reason.
func (m *dashModel) renderFooter(width int) string {
	var b strings.Builder
	switch {
	case m.stopped:
		b.WriteString(failStyle.Render("stopped  "))
		b.WriteString(warnStyle.Render(fit(m.stopReason, width-12)))
		b.WriteByte('\n')
	case m.finished:
		b.WriteString(okStyle.Render("run complete"))
		b.WriteByte('\n')
	}
	if m.holding {
		b.WriteString(okStyle.Render("press any key to close"))
	} else {
		b.WriteString(hint("ctrl+c", "quit"))
		b.WriteString(hintStyle.Render("  ·  agents are editable at each phase boundary"))
	}
	b.WriteByte('\n')
	return b.String()
}

// spinnerFrame returns one frame of the braille spinner.
func spinnerFrame(frame int) string {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return frames[frame%len(frames)]
}

// nonEmpty drops empty strings from a list.
func nonEmpty(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value != "" {
			out = append(out, value)
		}
	}
	return out
}

// fit truncates text to a display width. ANSI styling is preserved when the
// text fits and removed safely when it does not.
func fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(text) <= width {
		return text
	}
	return ansi.Truncate(text, width, "…")
}
