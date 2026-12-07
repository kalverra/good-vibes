package tui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/pricing"
	"github.com/kalverra/good-vibes/internal/runview"
)

// Terminal sizes below these thresholds cannot hold the split layouts without
// clipping, so the dashboard degrades to a single column.
const (
	compactViewportWidth  = 80
	compactViewportHeight = 20
)

// Hosted layout breakpoints. A wide hosted pane splits status and stats into two
// columns; a medium pane stacks them in one full-width column. The high ceiling
// keeps ultra-wide monitors readable without forcing a 96-column margin on
// normal windows.
const (
	hostedWideWidth       = 120
	hostedContentMaxWidth = 180
)

// render draws the dashboard frame without its trailing newline.
func (m *dashModel) render() string {
	return strings.TrimRight(m.renderFrame(), "\n")
}

// renderFrame draws the dashboard frame.
func (m *dashModel) renderFrame() string {
	width := m.frameWidth()
	if m.opts.HostedAgents {
		return m.renderHosted(width)
	}
	if m.compactViewport() {
		if m.view == viewFocus {
			return m.renderCompactFocus(width)
		}
		return m.renderCompact(width)
	}
	if m.view == viewFocus {
		return m.renderFocus(width)
	}

	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	leftWidth, rightWidth := m.masterDetailWidths()
	height := m.overviewBodyHeightWith(header, footer)
	left := m.renderMasterPane(leftWidth, height)
	right := m.renderDetailPane(rightWidth, height)

	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	b.WriteString(joinPanes(left, right, leftWidth, rightWidth, height))
	b.WriteByte('\n')
	b.WriteString(footer)
	return b.String()
}

// renderHosted draws the status-only composition for a run whose agents live in
// Herdr's native panes. A wide pane splits status and the Cost & Stats stack into
// two columns; a medium pane stacks the same sections in one full-width column.
// Compact terminals reduce the same sections to one column. Neither layout draws
// a Live Inspector or a Focus Mode minimap. The column is capped only at a high
// ceiling so normal and wide windows fill cleanly.
func (m *dashModel) renderHosted(width int) string {
	width = contentWidth(width, hostedContentMaxWidth)
	if m.compactViewport() {
		return m.renderCompact(width)
	}
	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	height := m.overviewBodyHeightWith(header, footer)
	body := ""
	switch {
	case m.logPane || m.statsPane:
		// The Event Log or full Stats view takes the whole body, so a long run
		// gets full width and height above the footer.
		body = m.renderMasterPane(width, height)
	case width >= hostedWideWidth && m.hasStats():
		// The Stage bar spans the frame; the status and stats columns share
		// the body beneath it.
		stage := m.renderStageBlock(width)
		bodyHeight := max(height-lineCount(stage), 1)
		leftWidth, rightWidth := m.hostedColumnWidths(width)
		left := m.renderStatusPane(leftWidth, bodyHeight, false, false)
		right := m.renderStats(rightWidth, bodyHeight)
		body = joinPanes(left, right, leftWidth, rightWidth, bodyHeight)
		if stage != "" {
			body = stage + "\n" + body
		}
	default:
		body = m.renderMasterPane(width, height)
	}

	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	b.WriteString(body)
	b.WriteByte('\n')
	b.WriteString(footer)
	return strings.TrimRight(b.String(), "\n")
}

// hostedColumnWidths splits a wide hosted pane into ~60% status and ~40% stats,
// reserving 3 columns for the " │ " divider.
func (m *dashModel) hostedColumnWidths(width int) (int, int) {
	left := max(width*3/5, 60)
	if width-3-left < 34 {
		left = max(width-3-34, 40)
	}
	right := max(width-3-left, 30)
	return left, right
}

// masterDetailWidths splits Overview Mode into ~55% left (Plan, Components,
// Stats) and ~45% right (full-height Live Inspector), reserving 3 columns
// for the " │ " divider.
func (m *dashModel) masterDetailWidths() (int, int) {
	width := m.frameWidth()
	left := max(width*11/20, 42)
	if width-3-left < 34 {
		left = max(width-3-34, 16)
	}
	right := max(width-3-left, 16)
	return left, right
}

// overviewBodyHeight is the room left for the Master-Detail split between the
// header and footer.
func (m *dashModel) overviewBodyHeight() int {
	width := m.frameWidth()
	return m.overviewBodyHeightWith(m.renderHeader(width), m.renderFooter(width))
}

func (m *dashModel) overviewBodyHeightWith(header, footer string) int {
	if m.height <= 0 {
		return 24
	}
	used := lineCount(header) + lineCount(footer)
	return max(m.height-used, 6)
}

// renderMasterPane draws the Stage bar, Plan, active Lanes, the COMPONENTS
// table, open Review Issues, and Cost & Stats, with explicit row budgets so the
// table never clips off short terminals. The full Event Log replaces the same
// stack while the `l` toggle is on.
func (m *dashModel) renderMasterPane(width, height int) string {
	return m.renderStatusPane(width, height, true, true)
}

// renderStatusPane draws the status stack. withStage includes the Stage bar and
// withStats includes the Cost & Stats band; a wide hosted layout draws both
// outside the column, so it passes false for each. While logPane is on, the
// Event Log fills the pane below the Stage bar instead of the status sections.
func (m *dashModel) renderStatusPane(width, height int, withStats, withStage bool) string {
	if height <= 0 {
		return ""
	}
	stage := ""
	if withStage {
		stage = m.renderStageBlock(width)
	}
	stageLines := lineCount(stage)
	if stageLines >= height {
		return trimBlockLines(stage, height)
	}
	if m.logPane {
		log := m.renderLogBody(width, height-stageLines)
		switch {
		case stage == "":
			return log
		case log == "":
			return stage
		default:
			return stage + "\n" + log
		}
	}
	if m.statsPane {
		stats := m.renderStats(width, height-stageLines)
		switch {
		case stage == "":
			return stats
		case stats == "":
			return stage
		default:
			return stage + "\n" + stats
		}
	}
	height -= stageLines

	plan := m.renderPlan(width)
	lanes := m.renderLanes(width)
	agents := m.renderComponents(width)

	planLines := lineCount(plan)
	lanesLines := lineCount(lanes)
	agentsLines := lineCount(agents)

	// Reserve the components table's fixed rows (header, verify row, failure
	// tails) before the plan and lanes take space. A tight budget must never
	// hide a failing check behind the plan.
	maxAgents := max(height, 0)
	stripFloor := min(m.componentStripMinRows(), maxAgents)
	availForAgents := max(height-min(planLines, 5)-min(lanesLines, 2), stripFloor)
	availForAgents = min(availForAgents, maxAgents)
	if agentsLines > availForAgents && len(m.agents) > 0 {
		limit := availForAgents
		if limit < 1 && maxAgents > 0 {
			limit = 1
		}
		agents = m.renderCompactComponents(width, limit)
		agentsLines = lineCount(agents)
	}

	// Open review findings outrank the plan, lanes, and stats, so they take
	// their rows first. The cap keeps a long review from crowding the frame.
	remaining := max(height-agentsLines, 0)
	issues := m.reviewIssuesWithin(width, min(remaining, reviewIssueRowCap))
	issuesLines := lineCount(issues)
	remaining -= issuesLines

	lanesBudget := min(lanesLines, remaining)
	remaining -= lanesBudget
	planBudget := min(planLines, remaining)
	remaining -= planBudget

	if lanesBudget < lanesLines {
		lanes = trimBlockLines(lanes, lanesBudget)
	}
	if planBudget < planLines {
		plan = windowPlanLines(plan, planBudget)
	}

	// NOW summarizes the active agent or verify check in a fixed snapshot
	// without a scrolling log. It yields to failing checks, open findings, and
	// the plan on short terminals.
	nowBlock := m.renderNow(width, min(remaining, nowBlockRowCap))
	remaining -= lineCount(nowBlock)

	// Cost & Stats has the lowest priority of the status sections, so it spends
	// whatever the plan and lanes left behind. Its own renderer sheds tables
	// cleanly when the budget is tight.
	stats := ""
	if withStats {
		stats = m.renderStats(width, remaining)
		remaining -= lineCount(stats)
	}

	var sections []string
	if stage != "" {
		sections = append(sections, stage)
	}
	if plan != "" {
		sections = append(sections, plan)
	}
	if lanes != "" {
		sections = append(sections, lanes)
	}
	if nowBlock != "" {
		sections = append(sections, nowBlock)
	}
	if agents != "" {
		sections = append(sections, agents)
	}
	if issues != "" {
		sections = append(sections, issues)
	}
	if stats != "" {
		sections = append(sections, stats)
	}

	sep := "\n"
	if len(sections) > 0 && remaining >= len(sections)+3 {
		sep = "\n\n"
	}
	return strings.Join(sections, sep)
}

// renderLogBody fills a pane with the tailed Event Log, including its divider.
// The caller owns the rows above it, such as the Stage bar and alert strip.
func (m *dashModel) renderLogBody(width, height int) string {
	if height <= 0 {
		return ""
	}
	return strings.TrimRight(m.renderActivityLimit(width, max(height-1, 0)), "\n")
}

func trimBlockLines(block string, limit int) string {
	if limit <= 0 || block == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(block, "\n"), "\n")
	if len(lines) <= limit {
		return strings.Join(lines, "\n")
	}
	return strings.Join(lines[:limit], "\n")
}

func windowPlanLines(plan string, budget int) string {
	if budget <= 0 || plan == "" {
		return ""
	}
	lines := strings.Split(strings.TrimRight(plan, "\n"), "\n")
	if len(lines) <= budget {
		return strings.Join(lines, "\n")
	}
	active := 0
	for i, line := range lines {
		if strings.Contains(line, "Pipeline") || strings.Contains(line, "working") {
			active = i
			break
		}
		if strings.Contains(line, "▸") {
			active = i
		}
	}
	start, end := windowRange(len(lines), active, budget)
	return strings.Join(lines[start:end], "\n")
}

// frameWidth returns the width every layout section draws into.
func (m *dashModel) frameWidth() int {
	width := m.width
	if width <= 0 {
		width = 100
	}
	if width < 20 {
		width = 20
	}
	return width
}

// compactViewport reports whether the terminal is too small for a split layout.
// An unknown dimension (zero) is not treated as narrow.
func (m *dashModel) compactViewport() bool {
	if m.width > 0 && m.width < compactViewportWidth {
		return true
	}
	return m.height > 0 && m.height < compactViewportHeight
}

// renderFocus draws the focused layout: a one-line phase summary, a vertical
// pipeline minimap on the left, and a full-height Live Inspector on the right.
func (m *dashModel) renderFocus(width int) string {
	var b strings.Builder
	b.WriteString(m.renderFocusSummary(width))
	b.WriteByte('\n')
	leftWidth, rightWidth := m.focusPaneWidths()
	height := m.focusBodyHeight()
	left := m.renderMinimap(leftWidth, height)
	right := m.renderFocusInspector(rightWidth, height)
	b.WriteString(joinPanes(left, right, leftWidth, rightWidth, height))
	b.WriteByte('\n')
	b.WriteString(m.renderFooter(width))
	return b.String()
}

// renderCompact draws Overview Mode as one stacked column when the terminal is
// too small for the split drawer. Every section keeps its own row budget, so a
// short terminal drops sections instead of clipping them. The Event Log takes
// the whole body while the `l` toggle is on.
func (m *dashModel) renderCompact(width int) string {
	header := m.renderHeader(width)
	footer := strings.TrimRight(m.renderFooter(width), "\n")

	if m.logPane || m.statsPane {
		blocks := []string{header}
		if stage := m.renderStageBlock(width); stage != "" {
			blocks = append(blocks, stage)
		}
		height := m.overviewBodyHeightWith(strings.Join(blocks, "\n"), footer)
		var body string
		if m.logPane {
			body = m.renderLogBody(width, height)
		} else {
			body = m.renderStats(width, height)
		}
		if body != "" {
			blocks = append(blocks, body)
		}
		if footer != "" {
			blocks = append(blocks, footer)
		}
		return strings.Join(blocks, "\n")
	}

	layout := m.compactLayout(width)

	blocks := []string{header}
	if stage := m.renderStageBlock(width); stage != "" {
		blocks = append(blocks, stage)
	}
	if layout.showPlan {
		if plan := m.renderCompactPlan(width); plan != "" {
			blocks = append(blocks, plan)
		}
	}
	if layout.showLanes {
		if lanes := m.renderLanes(width); lanes != "" {
			blocks = append(blocks, lanes)
		}
	}
	if agents := m.renderCompactComponents(width, layout.agentLimit); agents != "" {
		blocks = append(blocks, agents)
	}
	if issues := m.reviewIssuesWithin(width, layout.issueBudget); issues != "" {
		blocks = append(blocks, issues)
	}
	if layout.showStats {
		if stats := m.renderCompactStats(width); stats != "" {
			blocks = append(blocks, stats)
		}
	}
	if drawer := m.renderCompactDrawer(width, layout.drawerRows); drawer != "" {
		blocks = append(blocks, drawer)
	}
	if footer != "" {
		blocks = append(blocks, footer)
	}
	return strings.Join(blocks, "\n")
}

// renderCompactFocus draws Focus Mode as one column: the collapsed summary, a
// one-line pipeline, then the full-width Live Inspector.
func (m *dashModel) renderCompactFocus(width int) string {
	summary := m.renderFocusSummary(width)
	pipeline := fit(m.pipelineLine("", width), width)
	inspector := m.renderFocusInspector(width, m.compactFocusInspectorHeight())
	footer := strings.TrimRight(m.renderFooter(width), "\n")
	blocks := []string{summary, pipeline, inspector}
	if footer != "" {
		blocks = append(blocks, footer)
	}
	return strings.Join(blocks, "\n")
}

// compactFocusInspectorHeight is the room left for the inspector after the
// summary, one-line pipeline, and footer.
func (m *dashModel) compactFocusInspectorHeight() int {
	if m.height <= 0 {
		return 12
	}
	width := m.frameWidth()
	used := lineCount(m.renderFocusSummary(width)) + 1 + lineCount(m.renderFooter(width))
	return max(m.height-used, 3)
}

// renderCompactPlan folds the whole plan into one line naming the current phase
// and task.
func (m *dashModel) renderCompactPlan(width int) string {
	phase := m.runViewPhase(m.phase)
	if phase == nil {
		position := m.positionLine()
		if position == "" {
			return ""
		}
		return subtleStyle.Render(fit(position, width))
	}
	left := PhaseLabel(phase.Number, phase.Name)
	badges := ratingBadges(phaseRatings(*phase))
	countText := fmt.Sprintf("  (%d/%d tasks)", phase.TasksDone, phase.TasksTotal)
	if badges != "" {
		left = activeTextStyle.Render(left) + "  " + badges + activeTextStyle.Render(countText)
	} else {
		left = activeTextStyle.Render(left + countText)
	}
	right := ""
	if m.task > 0 {
		right = fmt.Sprintf("task %d", m.task)
	}
	return planLine(labelStyle.Render("▸ ")+left, subtleStyle.Render(right), width)
}

// renderCompactDrawer stacks the Live Inspector beneath the compact sections.
// The Event Log lives behind the `l` toggle, so it never takes drawer rows, and
// native hosted panes carry the agent output themselves.
func (m *dashModel) renderCompactDrawer(width, budget int) string {
	if budget < 2 || m.opts.HostedAgents {
		return ""
	}
	return strings.TrimRight(m.renderInspectorLimit(width, max(budget-1, 0)), "\n")
}

// compactDrawerBudget bounds the stacked drawer so the compact frame stays
// short.
func (m *dashModel) compactDrawerBudget() int {
	if m.height <= 0 {
		return 6
	}
	return min(max(m.height/3, 2), 8)
}

// compactLayout is the compact frame's row plan: which sections fit, how many
// agent rows the strip may draw, and how many rows the drawer gets. Rendering
// and scrolling both read it so the clamp matches what the frame draws.
type compactLayout struct {
	showPlan    bool
	showLanes   bool
	showStats   bool
	agentLimit  int
	issueBudget int
	drawerRows  int
}

// compactLayout computes the compact frame's section and row budgets. It holds
// back the components table's fixed rows before the plan and lanes spend the
// column, so a failing verify tail stays visible on a short terminal.
func (m *dashModel) compactLayout(width int) compactLayout {
	layout := compactLayout{agentLimit: -1, drawerRows: m.compactDrawerBudget()}
	if m.height <= 0 {
		layout.showPlan = m.renderCompactPlan(width) != ""
		layout.showLanes = m.renderLanes(width) != ""
		layout.showStats = m.renderCompactStats(width) != ""
		layout.issueBudget = reviewIssueRowCap
		return layout
	}

	remaining := max(m.height-lineCount(m.renderHeader(width))-lineCount(m.renderFooter(width)), 1)
	remaining = max(remaining-lineCount(m.renderStageBlock(width)), 1)
	if remaining > 3 {
		budget := min(remaining-1, compactIssueRowCap)
		if issues := m.reviewIssuesWithin(width, budget); issues != "" {
			layout.issueBudget = budget
			remaining -= lineCount(issues)
		}
	}
	stripFloor := min(m.componentStripMinRows(), max(remaining-2, 0))
	if remaining > 2 && remaining-2-1 >= stripFloor {
		if m.renderCompactPlan(width) != "" {
			layout.showPlan = true
			remaining--
		}
	}
	if lanes := m.renderLanes(width); lanes != "" {
		lanesLines := lineCount(lanes)
		if remaining-2-lanesLines >= stripFloor {
			layout.showLanes = true
			remaining -= lanesLines
		}
	}
	layout.agentLimit = max(remaining-2, stripFloor)
	if agents := m.renderCompactComponents(width, layout.agentLimit); agents != "" {
		remaining -= lineCount(agents)
	}
	// The one-line stats band outranks the Live Inspector drawer, but leaves the
	// inspector a pair of rows.
	if remaining >= 3 && m.renderCompactStats(width) != "" {
		layout.showStats = true
		remaining--
	}
	layout.drawerRows = min(m.compactDrawerBudget(), remaining)
	return layout
}

// lineCount counts the rendered rows in a block, ignoring a trailing newline.
func lineCount(block string) int {
	block = strings.TrimRight(block, "\n")
	if block == "" {
		return 0
	}
	return strings.Count(block, "\n") + 1
}

// renderFocusSummary collapses the plan into one run line above the split.
func (m *dashModel) renderFocusSummary(width int) string {
	left := titleStyle.Render("Implement") + "  " + valueStyle.Render(m.change)
	if badges := ratingBadges(m.changeRatings()); badges != "" {
		left += "  " + badges
	}
	if position := m.positionLine(); position != "" {
		left += subtleStyle.Render(" · ") + position
	}
	line := planLine(left, subtleStyle.Render(m.runStats()), width)
	return line + "\n" + subtleStyle.Render(strings.Repeat("─", width))
}

// focusPaneWidths splits Focus Mode into a 30% minimap and a 70% inspector.
func (m *dashModel) focusPaneWidths() (int, int) {
	width := m.frameWidth()
	left := max(width*3/10, 16)
	left = min(left, max(width/2-2, 16))
	right := max(width-left-3, 16)
	return left, right
}

// focusBodyHeight is the room left for the split panes under the summary and
// above the footer.
func (m *dashModel) focusBodyHeight() int {
	if m.height <= 0 {
		return 20
	}
	return max(m.height-5, 6)
}

// nowBlockRowCap bounds the NOW snapshot on the primary status pane.
const nowBlockRowCap = 5

// renderNow draws a fixed, non-scrolling snapshot of what is happening right
// now: the active agent's current action and elapsed time, tool mix, edited
// file count, and review state. It returns "" when idle or when rows < 2.
func (m *dashModel) renderNow(width, rows int) string {
	if rows < 2 || m.finished || m.stopped {
		return ""
	}
	if m.stage == stageVerify {
		return m.renderNowVerify(width, rows)
	}
	idx := m.focusIndex()
	if idx < 0 || idx >= len(m.agents) {
		return ""
	}
	agent := m.agents[idx]
	if agent.state != orchestrate.AgentWorking &&
		agent.activity.tools == 0 &&
		agent.doing == "" &&
		m.stage != stageReview {
		return ""
	}
	subject := agentLabel(agent)
	if model := m.agentRosterModel(agent); model != "" {
		subject += " · " + model
	}
	lines := []string{activityDivider("NOW", subject, width)}

	if action := m.nowActionText(agent); action != "" {
		lines = append(lines, nowFieldLine("Action", action, width))
	}
	if activity := nowActivityText(agent.activity); activity != "" {
		lines = append(lines, nowFieldLine("Activity", activity, width))
	}
	if touched := len(agent.activity.editedFiles); touched > 0 {
		noun := "files"
		if touched == 1 {
			noun = "file"
		}
		lines = append(lines, nowFieldLine("Touched", fmt.Sprintf("%d %s edited", touched, noun), width))
	}
	if review := m.nowReviewText(); review != "" {
		lines = append(lines, nowFieldLine("Review", review, width))
	}
	if len(lines) <= 1 {
		return ""
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return strings.Join(lines, "\n")
}

// renderNowVerify summarizes the active verification pass for the NOW block.
func (m *dashModel) renderNowVerify(width, rows int) string {
	checks := m.activeChecks()
	lines := []string{activityDivider("NOW", "verify", width)}
	running := ""
	passed, failed := 0, 0
	for _, check := range checks {
		switch check.State {
		case orchestrate.CheckRunning:
			if running == "" {
				running = check.Name
				if timing := verifyCheckTiming(check, m.now()); timing != "" {
					running += " (" + timing + ")"
				}
			}
		case orchestrate.CheckPassed, orchestrate.CheckSkipped:
			passed++
		case orchestrate.CheckFailed:
			failed++
		}
	}
	if running != "" {
		lines = append(lines, nowFieldLine("Action", "running "+running, width))
	} else {
		lines = append(lines, nowFieldLine("Action", "running verify checks", width))
	}
	if len(checks) > 0 {
		summary := fmt.Sprintf("%d/%d checks passed", passed, len(checks))
		if failed > 0 {
			summary = fmt.Sprintf("%d failed · %s", failed, summary)
		}
		lines = append(lines, nowFieldLine("Progress", summary, width))
	}
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return strings.Join(lines, "\n")
}

// nowActionText formats the active agent's current action and how long it has
// been running.
func (m *dashModel) nowActionText(agent agentCard) string {
	text := agent.activity.action
	if text == "" {
		text = agent.doing
	}
	if text == "" {
		if agent.state == orchestrate.AgentWorking {
			return "thinking…"
		}
		return ""
	}
	if agent.state == orchestrate.AgentWorking && !agent.activity.actionAt.IsZero() {
		if elapsed := m.now().Sub(agent.activity.actionAt); elapsed >= time.Second {
			text += " (" + formatPlanDuration(elapsed) + ")"
		}
	}
	return text
}

// nowActivityText summarizes turn and tool counts for the active task.
func nowActivityText(act agentActivity) string {
	var parts []string
	if act.turns > 0 {
		parts = append(parts, fmt.Sprintf("turn %d", act.turns))
	}
	if act.tools > 0 {
		noun := "tools"
		if act.tools == 1 {
			noun = "tool"
		}
		mix := make([]string, 0, 3)
		if act.edits > 0 {
			mix = append(mix, fmt.Sprintf("%d edit", act.edits))
		}
		if act.cmds > 0 {
			mix = append(mix, fmt.Sprintf("%d cmd", act.cmds))
		}
		if act.reads > 0 {
			mix = append(mix, fmt.Sprintf("%d read", act.reads))
		}
		toolText := fmt.Sprintf("%d %s", act.tools, noun)
		if len(mix) > 0 {
			toolText += " (" + strings.Join(mix, " · ") + ")"
		}
		parts = append(parts, toolText)
	}
	return strings.Join(parts, " · ")
}

// nowReviewText summarizes the current task's review status.
func (m *dashModel) nowReviewText() string {
	findings := m.reviewFindings()
	if len(findings) > 0 {
		if m.round > 0 {
			return fmt.Sprintf("%s (round %d)", issueCount(len(findings)), m.round)
		}
		return issueCount(len(findings))
	}
	if m.stage == stageReview {
		return "reviewing changes…"
	}
	if m.changesRequested && m.round > 1 {
		return fmt.Sprintf("fixing feedback (round %d)", m.round)
	}
	return ""
}

// nowFieldLine renders one aligned label/value row inside the NOW block.
func nowFieldLine(label, value string, width int) string {
	prefix := "  " + subtleStyle.Render(padRight(label, 9)) + " "
	room := max(width-lipgloss.Width(prefix), 8)
	return prefix + fit(value, room)
}

// renderStats draws the Cost & Stats band: run totals, the token/cost
// breakdown, and optional per-phase, per-role, per-stage, and per-model
// tables. A section that does not fit whole is dropped instead of clipped, so
// the band never hides a total behind a partial table.
func (m *dashModel) renderStats(width, rows int) string {
	if rows <= 0 || !m.hasStats() {
		return ""
	}
	usage := m.runView.Usage
	header := activityDivider("COST & STATS", "", width)
	totals := planLine(
		valueStyle.Render(m.statsCost(usage)),
		subtleStyle.Render(m.statsClockSummary(usage)),
		width,
	)
	tokenTable := m.statsTokenTable(width)

	// When the full token breakdown table fits alongside header and totals,
	// use it directly instead of repeating the compact one-line token summary.
	var required []string
	var startTables []string
	if len(tokenTable) > 0 && 2+len(tokenTable) <= rows {
		required = []string{header, totals}
		startTables = tokenTable
	} else {
		tokens := subtleStyle.Render(fit(statsTokenLine(usage), width))
		required = []string{header, totals, tokens}
		if len(required) > rows {
			required = []string{totals, tokens}
		}
		if len(required) > rows {
			required = []string{totals}
		}
		if len(required) > rows {
			return ""
		}
	}

	lines := append([]string{}, required...)
	if len(startTables) > 0 {
		lines = append(lines, startTables...)
	}
	for _, table := range m.statsTables(width) {
		if len(lines)+len(table) > rows {
			break
		}
		lines = append(lines, table...)
	}
	return strings.Join(lines, "\n")
}

// hasStats reports whether the run view has usage worth drawing.
func (m *dashModel) hasStats() bool {
	return m.runView != nil && !m.runView.Usage.Empty()
}

// statsCost renders a run's total spend, or a dash when no harness priced it.
func (m *dashModel) statsCost(usage orchestrate.Usage) string {
	if !usage.HasCost {
		return "$—"
	}
	return formatPlanCost(usage.CostUSD)
}

// statsDuration renders a run's active duration, falling back to the live
// wall-clock window before the run view has recorded time.
func (m *dashModel) statsDuration(usage orchestrate.Usage) string {
	duration := time.Duration(usage.DurationMS) * time.Millisecond
	if duration <= 0 && !m.started.IsZero() {
		duration = max(m.now().Sub(m.started), 0)
	}
	return formatPlanDuration(duration)
}

// statsClockSummary labels the billed duration and, when a task is live, its
// active elapsed time so the stats clock never looks out of sync with the HUD.
func (m *dashModel) statsClockSummary(usage orchestrate.Usage) string {
	billed := m.statsDuration(usage)
	if !m.finished && !m.stopped {
		if live, ok := m.taskElapsed(); ok && live > 0 && usage.DurationMS > 0 {
			return fmt.Sprintf("billed %s · live %s", billed, formatPlanDuration(live))
		}
	}
	return billed
}

// statsTokenLine names the token kinds and the cache hit rate on one line.
func statsTokenLine(usage orchestrate.Usage) string {
	hit := ""
	if rate, ok := usage.CacheHitRate(); ok {
		hit = fmt.Sprintf(" (%.0f%%)", rate*100)
	}
	return fmt.Sprintf("new %s · cached %s%s · out %s",
		formatTokens(usage.FreshInput()), formatTokens(usage.CacheReadTokens), hit,
		formatTokens(usage.OutputTokens))
}

// tokenCostSplit holds per-bucket estimated token costs and cache savings.
type tokenCostSplit struct {
	input  float64
	cached float64
	output float64
	saved  float64
	priced bool
}

// estimateTokenCosts splits spend across fresh input, cached input, and output
// tokens using the price catalog. When every model with tokens has a published
// price and total spend is known, the buckets are scaled to sum to CostUSD.
func (m *dashModel) estimateTokenCosts(usage orchestrate.Usage) tokenCostSplit {
	prices := m.opts.Catalog.Prices()
	if prices == nil || len(usage.Models) == 0 {
		return tokenCostSplit{}
	}
	var split tokenCostSplit
	for name, mu := range usage.Models {
		if mu.TotalTokens() == 0 {
			continue
		}
		price, ok := prices.Price("", name)
		if !ok {
			return tokenCostSplit{}
		}
		addTokenCost(&split, mu, price)
	}
	estTotal := split.input + split.cached + split.output
	if estTotal <= 0 {
		return tokenCostSplit{}
	}
	if usage.HasCost && usage.CostUSD > 0 {
		scale := usage.CostUSD / estTotal
		split.input *= scale
		split.cached *= scale
		split.output *= scale
	}
	split.priced = true
	return split
}

func addTokenCost(split *tokenCostSplit, u orchestrate.Usage, p pricing.Price) {
	fresh := u.FreshInput()
	readRate := p.CacheRead
	if readRate == 0 {
		readRate = p.Input
	}
	writeRate := p.CacheWrite
	if writeRate == 0 {
		writeRate = p.Input
	}
	split.input += float64(fresh) * p.Input / 1_000_000
	split.cached += (float64(u.CacheReadTokens)*readRate + float64(u.CacheWriteTokens)*writeRate) / 1_000_000
	split.output += float64(u.OutputTokens) * p.Output / 1_000_000
	if p.Input > readRate && u.CacheReadTokens > 0 {
		split.saved += float64(u.CacheReadTokens) * (p.Input - readRate) / 1_000_000
	}
}

// statsTokenTable breaks tokens into Input (fresh), Cached, and Output rows
// with shares, per-bucket costs, cost bars, and estimated cache savings.
func (m *dashModel) statsTokenTable(width int) []string {
	usage := m.runView.Usage
	if usage.InputTokens == 0 && usage.OutputTokens == 0 {
		return nil
	}
	split := m.estimateTokenCosts(usage)
	fresh := usage.FreshInput()
	cached := usage.CacheReadTokens + usage.CacheWriteTokens
	out := usage.OutputTokens
	totalTok := max(fresh+cached+out, 1)

	freshInShare := "—"
	cachedInShare := "—"
	if usage.InputTokens > 0 {
		freshInShare = fmt.Sprintf("%.0f%%", float64(fresh)/float64(usage.InputTokens)*100)
		cachedInShare = fmt.Sprintf("%.0f%%", float64(cached)/float64(usage.InputTokens)*100)
	}

	costTotal := split.input + split.cached + split.output
	row := func(label string, count int, share string, cost float64) string {
		left := fmt.Sprintf("  %-6s  %5s", label, formatTokens(count))
		var right string
		if split.priced && costTotal > 0 {
			right = fmt.Sprintf("%4s  %6s  %s", share, formatPlanCost(cost), shareBar(cost/costTotal, costBarCells))
		} else {
			right = fmt.Sprintf("%4s  %s", share, shareBar(float64(count)/float64(totalTok), costBarCells))
		}
		return planLine(valueStyle.Render(left), subtleStyle.Render(right), width)
	}

	lines := []string{
		subtleStyle.Render(fit("Tokens & Cost", width)),
		row("Input", fresh, freshInShare, split.input),
		row("Cached", cached, cachedInShare, split.cached),
		row("Output", out, "—", split.output),
	}
	if rate, ok := usage.CacheHitRate(); ok {
		summary := fmt.Sprintf("  cache hit %.0f%%", rate*100)
		if split.priced && split.saved >= 0.005 {
			summary += " · est. saved ~" + formatPlanCost(split.saved)
		}
		lines = append(lines, subtleStyle.Render(fit(summary, width)))
	}
	return lines
}

// statsTables builds the optional breakdown tables in shedding order: By Phase,
// By Role, By Stage, then By Model.
func (m *dashModel) statsTables(width int) [][]string {
	tables := make([][]string, 0, 4)
	if phases := m.statsPhaseTable(width); len(phases) > 0 {
		tables = append(tables, phases)
	}
	if roles := m.statsRoleTable(width); len(roles) > 0 {
		tables = append(tables, roles)
	}
	if stage := m.statsStageTable(width); len(stage) > 0 {
		tables = append(tables, stage)
	}
	if models := m.statsModelTable(width); len(models) > 0 {
		tables = append(tables, models)
	}
	return tables
}

// statsPhaseTable lists timing, spend, and a relative cost bar for each phase
// and the final gate. Long runs of unstarted phases fold into one row.
func (m *dashModel) statsPhaseTable(width int) []string {
	if m.runView == nil || len(m.runView.Phases) == 0 {
		return nil
	}
	phases := m.runView.Phases
	hasPhaseUsage := false
	for _, p := range phases {
		if !p.Usage.Empty() {
			hasPhaseUsage = true
			break
		}
	}
	if !hasPhaseUsage {
		return nil
	}
	totalCost := m.runView.Usage.CostUSD
	if !m.runView.Usage.HasCost || totalCost <= 0 {
		totalCost = 0
		for _, p := range phases {
			if p.Usage.HasCost {
				totalCost += p.Usage.CostUSD
			}
		}
	}
	foldQueued := len(phases) > 5
	lines := []string{subtleStyle.Render(fit("By Phase", width))}
	for i := 0; i < len(phases); {
		p := phases[i]
		if foldQueued && p.State == runview.PhaseQueued && p.Usage.Empty() {
			end := i
			for end < len(phases) && phases[end].State == runview.PhaseQueued && phases[end].Usage.Empty() {
				end++
			}
			if end-i >= 2 {
				span := fmt.Sprintf("P%d–P%d", phases[i].Number, phases[end-1].Number)
				right := subtleStyle.Render(fmt.Sprintf("%6s  %6s  %s", "—", "—", shareBar(0, costBarCells)))
				lines = append(lines, planLine("  "+subtleStyle.Render(span), right, width))
				i = end
				continue
			}
		}
		label := fmt.Sprintf("P%d", p.Number)
		if name := phaseShortName(p); name != "" {
			label += " " + name
		}
		dur := "—"
		if p.Usage.DurationMS > 0 {
			dur = formatPlanDuration(time.Duration(p.Usage.DurationMS) * time.Millisecond)
		}
		cost := "—"
		var share float64
		if p.Usage.HasCost {
			cost = formatPlanCost(p.Usage.CostUSD)
			if totalCost > 0 {
				share = p.Usage.CostUSD / totalCost
			}
		}
		right := subtleStyle.Render(fmt.Sprintf("%6s  %6s  %s", dur, cost, shareBar(share, costBarCells)))
		nameStyle := subtleStyle
		if p.State == runview.PhaseActive || p.State == runview.PhaseDone || !p.Usage.Empty() {
			nameStyle = valueStyle
		}
		lines = append(lines, planLine("  "+nameStyle.Render(label), right, width))
		i++
	}
	if m.runView.Final != nil {
		right := subtleStyle.Render(fmt.Sprintf("%6s  %6s  %s", "—", "—", shareBar(0, costBarCells)))
		lines = append(lines, planLine("  "+subtleStyle.Render("Final gate"), right, width))
	}
	return lines
}

// statsRoleTable lists each role's active time, spend, share, and cost bar.
func (m *dashModel) statsRoleTable(width int) []string {
	usage := m.runView.Usage
	shares := usage.RoleShares()
	if len(shares) == 0 {
		return nil
	}
	names := make([]string, 0, len(shares))
	for name := range shares {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if a, b := statsRoleRank(names[i]), statsRoleRank(names[j]); a != b {
			return a < b
		}
		return names[i] < names[j]
	})
	lines := []string{subtleStyle.Render(fit("By Role", width))}
	for _, name := range names {
		role := usage.Roles[name]
		duration := formatPlanDuration(time.Duration(role.DurationMS) * time.Millisecond)
		cost := "$—"
		share := "—"
		var costShare float64
		if role.HasCost {
			cost = formatPlanCost(role.CostUSD)
			costShare = shares[name].Cost
			share = fmt.Sprintf("%.0f%%", costShare*100)
		}
		right := subtleStyle.Render(duration + "  " + cost + "  " + share + "  " + shareBar(costShare, costBarCells))
		lines = append(lines, planLine("  "+valueStyle.Render(name), right, width))
	}
	return lines
}

// statsRoleRank orders the By Role table: the worker first, then reviewers,
// then any other role alphabetically.
func statsRoleRank(name string) int {
	switch {
	case name == "worker":
		return 0
	case strings.HasPrefix(name, "reviewer"):
		return 1
	default:
		return 2
	}
}

// statsStageTable lists where the run's active time went, using the same time
// ledger as summary.md.
func (m *dashModel) statsStageTable(width int) []string {
	usage := m.runView.Usage
	if !usage.HasLedger() {
		return nil
	}
	var commands []orchestrate.CommandStat
	var checks []orchestrate.CheckTally
	if m.runView.Run != nil {
		commands = m.runView.Run.Commands
		checks = m.runView.Run.GateChecks
	}
	ledger := orchestrate.BuildTimeLedger(usage, commands, checks)
	if len(ledger.Buckets) == 0 {
		return nil
	}
	lines := []string{subtleStyle.Render(fit("By Stage", width))}
	for _, bucket := range ledger.Buckets {
		label := statsStageLabel(bucket.Label)
		right := subtleStyle.Render(
			formatPlanDuration(time.Duration(bucket.DurationMS)*time.Millisecond) +
				fmt.Sprintf("  %.0f%%  ", bucket.Share*100) +
				timeShareBar(bucket.Share),
		)
		lines = append(lines, planLine("  "+valueStyle.Render(label), right, width))
	}
	return lines
}

// statsStageLabel normalizes ledger labels to match the dashboard stage bar.
func statsStageLabel(label string) string {
	if label == "Gate checks" {
		return "Verify checks"
	}
	return label
}

// statsModelTable lists each model's tokens, spend, and cost bar, highest spend
// first, using the catalog's human-readable name when available.
func (m *dashModel) statsModelTable(width int) []string {
	models := m.runView.Usage.ModelsByCost()
	if len(models) == 0 {
		return nil
	}
	totalCost := m.runView.Usage.CostUSD
	lines := []string{subtleStyle.Render(fit("By Model", width))}
	for _, model := range models {
		cost := "$—"
		var costShare float64
		if model.Usage.HasCost {
			cost = formatPlanCost(model.Usage.CostUSD)
			if totalCost > 0 {
				costShare = model.Usage.CostUSD / totalCost
			}
		}
		right := subtleStyle.Render(
			formatTokens(model.Usage.TotalTokens()) + "  " + cost + "  " + shareBar(costShare, costBarCells),
		)
		name := m.statsModelName(model.Model)
		lines = append(lines, planLine("  "+valueStyle.Render(name), right, width))
	}
	return lines
}

// statsModelName resolves a usage model id to its friendly catalog name,
// falling back to the cleaned provider/model id.
func (m *dashModel) statsModelName(model string) string {
	if name := m.opts.Catalog.NameFor("", model); name != "" {
		return name
	}
	return parseModelID(model).plain()
}

// renderCompactStats draws the compact frame's one-line Cost & Stats summary.
func (m *dashModel) renderCompactStats(width int) string {
	if !m.hasStats() {
		return ""
	}
	usage := m.runView.Usage
	parts := []string{m.statsCost(usage), m.statsDuration(usage)}
	if usage.InputTokens > 0 {
		cached := formatTokens(usage.CacheReadTokens) + " cached"
		if rate, ok := usage.CacheHitRate(); ok {
			cached += fmt.Sprintf(" (%.0f%%)", rate*100)
		}
		parts = append(parts, cached)
	}
	return subtleStyle.Render(fit(strings.Join(parts, " · "), width))
}

// timeBarCells and costBarCells set the widths of share progress bars.
const (
	timeBarCells = 10
	costBarCells = 8
)

// timeShareBar renders a bucket's share as a ten-cell bar.
func timeShareBar(share float64) string {
	return shareBar(share, timeBarCells)
}

// shareBar renders a 0..1 share as a fixed-cell progress bar.
func shareBar(share float64, cells int) string {
	filled := int(max(share, 0)*float64(cells) + 0.5)
	filled = min(max(filled, 0), cells)
	return strings.Repeat("█", filled) + strings.Repeat("░", cells-filled)
}

// joinPanes pads two blocks to the same height and joins them with a rule.
func joinPanes(left, right string, leftWidth, rightWidth, height int) string {
	leftLines := padPane(left, leftWidth, height)
	rightLines := padPane(right, rightWidth, height)
	separator := " " + subtleStyle.Render("│") + " "
	lines := make([]string, 0, height)
	for i := range height {
		lines = append(lines, leftLines[i]+separator+rightLines[i])
	}
	return strings.Join(lines, "\n")
}

// padPane fits every line to one pane column and pads the block to height.
func padPane(block string, width, height int) []string {
	lines := strings.Split(block, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, line := range lines {
		lines[i] = fit(line, width)
		if pad := width - lipgloss.Width(lines[i]); pad > 0 {
			lines[i] += strings.Repeat(" ", pad)
		}
	}
	return lines
}

// renderMinimap draws the pipeline vertically beside the Focus Mode inspector,
// then lists the lineup compactly so a person can see every agent at once.
func (m *dashModel) renderMinimap(width, height int) string {
	var b strings.Builder
	b.WriteString(activityDivider("Pipeline", "", width))
	b.WriteByte('\n')
	summary := m.gateSummary()
	nodes := []string{
		m.chip("worker", m.stageState(stageWorker), "◉"),
		m.chip(m.verifyLabel(), m.verifyState(), "✓"),
		m.chip(m.reviewLabel(), m.reviewState(), "◉"),
		m.chip("gate", m.gateChipState(summary), "Σ"),
		m.chip("approved", m.approvedState(), "★"),
	}
	for i, node := range nodes {
		if i > 0 {
			b.WriteString(subtleStyle.Render(m.minimapConnector(i - 1)))
			b.WriteByte('\n')
		}
		b.WriteString("  " + fit(node, max(width-2, 1)))
		b.WriteByte('\n')
	}
	if len(m.agents) == 0 || height <= 8 {
		return padFocusPane(b.String(), width, height)
	}
	b.WriteString(activityDivider("Agents", "", width))
	b.WriteByte('\n')
	focused := m.focusIndex()
	for i, agent := range m.agents {
		marker := "  "
		if i == focused {
			marker = labelStyle.Render("★ ")
		}
		label := fmt.Sprintf("%s%d %s", marker, agent.index+1, agentLabel(agent))
		b.WriteString(planLine(label, m.agentStatus(agent), max(width-2, 1)))
		b.WriteByte('\n')
	}
	return padFocusPane(b.String(), width, height)
}

// minimapConnector draws the vertical link between two pipeline nodes. Rework
// rounds point the link up, toward the worker.
func (m *dashModel) minimapConnector(index int) string {
	base := "  │"
	if m.reworking() {
		base = "  ▲"
	}
	if m.passing != index {
		return base
	}
	frames := []string{"  ◆", "  │", "  ◆", "  │"}
	if m.reworking() {
		frames = []string{"  ◆", "  ▲", "  ◆", "  ▲"}
	}
	frame := int(m.now().Sub(m.passingAt)/(120*time.Millisecond)) % len(frames)
	return barStyle.Render(frames[frame])
}

// renderDetailPane fills the right column of Overview Mode with the Live
// Inspector at full body height.
func (m *dashModel) renderDetailPane(width, height int) string {
	return m.renderInspectorPane(width, height, false)
}

// renderFocusInspector fills the right pane with the pinned agent's identity,
// verdict breakdown, and scrollable tool and thought stream. It pads itself to
// the full pane height so the deep-dive inspector never leaves dead rows for
// the outer join to fill.
func (m *dashModel) renderFocusInspector(width, height int) string {
	return m.renderInspectorPane(width, height, true)
}

func (m *dashModel) renderInspectorPane(width, height int, focus bool) string {
	index := m.focusIndex()
	right := ""
	if index >= 0 {
		if m.autoFollow {
			right = "★ following"
		} else {
			right = "[PINNED]"
		}
	}
	var b strings.Builder
	b.WriteString(activityDivider("Live Inspector", m.inspectorScrollLabel(right, index), width))
	b.WriteByte('\n')
	if index < 0 {
		b.WriteString(subtleStyle.Render("  no agents"))
		b.WriteByte('\n')
		return padFocusPane(b.String(), width, height)
	}
	for _, line := range m.inspectorLines(index, width, max(height-1, 0), focus) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return padFocusPane(b.String(), width, height)
}

// padFocusPane fits a Focus Mode pane to its full width and height.
func padFocusPane(block string, width, height int) string {
	return strings.Join(padPane(block, width, max(height, 0)), "\n")
}

// renderLanes draws one row per running parallel lane. A sequential run has no
// rows, so the section disappears.
func (m *dashModel) renderLanes(width int) string {
	running := m.runningLanes()
	if len(running) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(activityDivider("Lanes", fmt.Sprintf("%d running", len(running)), width))
	for _, lane := range running {
		left := fmt.Sprintf("  lane %d  %s", lane.Number, PhaseLabel(lane.Phase, lane.PhaseName))
		task := fmt.Sprintf("task %d", lane.Task)
		if lane.TasksTotal > 0 {
			task = fmt.Sprintf("task %d/%d", lane.Task, lane.TasksTotal)
		}
		right := fmt.Sprintf("%s  round %d/%d", task, lane.Round, lane.MaxRounds)
		if lane.VerifyFails > 0 {
			right += fmt.Sprintf("  verify %d/%d", lane.VerifyFails, lane.MaxVerifyFails)
		}
		if lane.TaskText != "" {
			left += "  " + lane.TaskText
		}
		b.WriteByte('\n')
		b.WriteString(planLine(left, subtleStyle.Render(right), width))
		if checks := m.laneCheckLine(lane); checks != "" {
			b.WriteByte('\n')
			b.WriteString(subtleStyle.Render(fit("    verify "+checks, width)))
		}
	}
	return b.String()
}

// runningLanes returns the current group's running lanes in view order.
func (m *dashModel) runningLanes() []runview.Lane {
	if m.runView == nil {
		return nil
	}
	running := make([]runview.Lane, 0, len(m.runView.Lanes))
	for _, lane := range m.runView.Lanes {
		if lane.Status == orchestrate.LaneRunning {
			running = append(running, lane)
		}
	}
	return running
}

// renderHeader draws the shared header bar with the run's totals on the right.
// Before the first run view arrives, the live phase and verify position take a
// second line under the title.
func (m *dashModel) renderHeader(width int) string {
	title := "Implement  " + m.change
	if badges := ratingBadges(m.changeRatings()); badges != "" {
		title += "  " + badges
	}
	if m.profile != "" {
		title += "  · " + m.profile
	}
	bar := renderHeaderBar(title, m.runStats(), width)
	if m.runView == nil {
		if position := m.positionLine(); position != "" {
			lines := strings.SplitN(bar, "\n", 2)
			return lines[0] + "\n" + subtleStyle.Render(fit(position, width)) + "\n" + lines[1]
		}
	}
	return bar
}

// positionLine names the phase, task, and round when the view has not arrived.
func (m *dashModel) positionLine() string {
	parts := make([]string, 0, 2)
	if m.phase > 0 {
		parts = append(parts, PhaseLabel(m.phase, m.phaseName))
	}
	position := fmt.Sprintf("task %d  round %d/%d", m.task, m.round, m.maxRounds)
	if m.verifyFails > 0 {
		position += fmt.Sprintf("  verify %d/%d", m.verifyFails, m.maxVerifyFails)
	}
	if m.taskText != "" {
		position += "  " + m.taskText
	}
	if m.task > 0 {
		parts = append(parts, position)
	}
	return strings.Join(parts, "  ·  ")
}

// runStats is the global task, spend, and time cluster.
func (m *dashModel) runStats() string {
	parts := make([]string, 0, 3)
	if m.runView != nil {
		if m.runView.TasksTotal > 0 {
			parts = append(parts, fmt.Sprintf("%d/%d tasks", m.runView.TasksDone, m.runView.TasksTotal))
		}
		if m.runView.Usage.HasCost {
			parts = append(parts, formatPlanCost(m.runView.Usage.CostUSD))
		} else {
			parts = append(parts, "$—")
		}
	}
	elapsed := m.now().Sub(m.started).Round(time.Second)
	if !m.finished {
		parts = append(parts, formatPlanDuration(elapsed))
	}
	return strings.Join(parts, " · ")
}

// planFoldRun is the shortest run of consecutive done or queued phases that
// collapses into one summary row.
const planFoldRun = 3

// renderPlan draws numbered phase rows around the run's position. Consecutive
// done or queued phases fold into one line, and only the active phase opens to
// show its completed tasks as one quiet line plus the active task summary.
func (m *dashModel) renderPlan(width int) string {
	if m.runView == nil || len(m.runView.Phases) == 0 {
		return ""
	}
	phases := m.runView.Phases
	current := m.currentPhaseIndex()
	lines := make([]string, 0, len(phases)+3)
	for i := 0; i < len(phases); {
		phase := phases[i]
		if i != current && (phase.State == runview.PhaseDone || phase.State == runview.PhaseQueued) {
			end := i
			for end < len(phases) && end != current && phases[end].State == phase.State {
				end++
			}
			if end-i >= planFoldRun {
				lines = append(lines, m.renderFoldedPhases(phases[i:end], width))
				i = end
				continue
			}
		}
		lines = append(lines, m.renderPhaseRow(phase, i == current, width))
		if i == current {
			lines = append(lines, m.renderPhaseTasks(phase, width)...)
		}
		i++
	}
	if m.runView.Final != nil {
		lines = append(lines, m.renderFinalGate(width))
	}
	return strings.Join(lines, "\n")
}

// renderPhaseRow draws one phase as a single numbered row.
func (m *dashModel) renderPhaseRow(phase runview.Phase, current bool, width int) string {
	title := fmt.Sprintf("P%d", phase.Number)
	if name := phaseShortName(phase); name != "" {
		title += "  " + name
	}
	switch {
	case current:
		return planLine(
			labelStyle.Render("▾ ")+activeTextStyle.Render(title),
			subtleStyle.Render(m.phaseCluster(phase, true)),
			width,
		)
	case phase.State == runview.PhaseDone:
		return planLine(
			okStyle.Render("✓ ")+doneTextStyle.Render(title),
			doneTextStyle.Render(m.phaseCluster(phase, false)),
			width,
		)
	default:
		right := taskCount(phase.TasksTotal)
		if badges := ratingBadges(phaseRatings(phase)); badges != "" {
			right += "  " + badges
		}
		return subtleStyle.Render(planLine("○ "+title, right, width))
	}
}

// renderFoldedPhases collapses a run of phases with the same state into one
// row, summing their tasks, spend, and time.
func (m *dashModel) renderFoldedPhases(phases []runview.Phase, width int) string {
	first, last := phases[0], phases[len(phases)-1]
	tasks := 0
	usage := orchestrate.Usage{}
	for _, phase := range phases {
		tasks += phase.TasksTotal
		usage = usage.Add(phase.Usage)
	}
	span := fmt.Sprintf("P%d–P%d", first.Number, last.Number)
	if first.State == runview.PhaseDone {
		left := okStyle.Render("✓ ") + doneTextStyle.Render(span+fmt.Sprintf("  (%s)", taskCount(tasks)))
		right := ""
		if costDur := planCostDurFromUsage(usage); costDur != "" {
			right = doneTextStyle.Render(costDur)
		}
		return planLine(left, right, width)
	}
	left := subtleStyle.Render("○ " + span)
	right := fmt.Sprintf("%d phases · %s", len(phases), taskCount(tasks))
	return subtleStyle.Render(planLine(left, right, width))
}

// phaseShortName drops a redundant "Phase N:" prefix from a phase title.
func phaseShortName(phase runview.Phase) string {
	name := strings.TrimSpace(phase.Name)
	prefix := fmt.Sprintf("Phase %d:", phase.Number)
	if strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
		return strings.TrimSpace(name[len(prefix):])
	}
	return name
}

// reviewIssueRowCap bounds the Review Issues section on the primary view. The
// header, findings, and any "+K more" line share the budget.
const reviewIssueRowCap = 7

// compactIssueRowCap is the tighter Review Issues budget on a short terminal.
const compactIssueRowCap = 4

// reviewFindings returns the open findings to show. The loaded view carries the
// parsed review round; before the first reload after a verdict, the live
// inspector buffers supply the same text.
func (m *dashModel) reviewFindings() []runview.ReviewFinding {
	if m.runView != nil && len(m.runView.OpenFindings) > 0 {
		return m.runView.OpenFindings
	}
	return m.liveReviewFindings()
}

// liveReviewFindings collects each reviewer's latest rejecting verdict from the
// live event stream until a view reload replaces it with OpenFindings.
func (m *dashModel) liveReviewFindings() []runview.ReviewFinding {
	if !m.changesRequested {
		return nil
	}
	findings := make([]runview.ReviewFinding, 0)
	for _, agent := range m.agents[1:] {
		buffer, ok := m.inspectors[agent.index]
		if !ok || len(buffer.verdicts) == 0 {
			continue
		}
		verdict := buffer.verdicts[len(buffer.verdicts)-1]
		if verdict.approved {
			continue
		}
		for _, item := range verdict.items {
			findings = append(findings, runview.ReviewFinding{
				Reviewer: agentLabel(agent),
				Text:     item,
			})
		}
	}
	return findings
}

// renderReviewIssues draws the newest round's open findings under a REVIEW
// ISSUES header. A limit below zero shows every finding; zero hides the section.
// A positive limit caps finding rows and adds a quiet "+K more" line.
func (m *dashModel) renderReviewIssues(width, limit int) string {
	findings := m.reviewFindings()
	if len(findings) == 0 || limit == 0 {
		return ""
	}
	if limit < 0 || limit > len(findings) {
		limit = len(findings)
	}
	lines := make([]string, 0, limit+2)
	lines = append(lines, activityDivider(fmt.Sprintf("REVIEW ISSUES (%d)", len(findings)), "", width))
	for _, finding := range findings[:limit] {
		lines = append(lines, m.renderReviewFinding(finding, width))
	}
	if hidden := len(findings) - limit; hidden > 0 {
		lines = append(lines, subtleStyle.Render(fit(fmt.Sprintf("  +%d more", hidden), width)))
	}
	return strings.Join(lines, "\n")
}

// reviewIssuesWithin renders the section only when it fits the row budget. It
// tries fewer findings and then a "+K more" fold so the block never clips.
func (m *dashModel) reviewIssuesWithin(width, rows int) string {
	if rows <= 0 {
		return ""
	}
	findings := m.reviewFindings()
	for limit := min(len(findings), max(rows-1, 0)); limit >= 0; limit-- {
		candidate := m.renderReviewIssues(width, limit)
		if lineCount(candidate) <= rows {
			return candidate
		}
	}
	return ""
}

// renderReviewFinding draws one finding on a single line, highlighting its
// bracketed category and naming the reviewer at the quiet right edge.
func (m *dashModel) renderReviewFinding(finding runview.ReviewFinding, width int) string {
	category, body := splitFindingCategory(finding.Text)
	left := "  " + subtleStyle.Render("•") + " "
	if category != "" {
		left += labelStyle.Render(category) + " "
	}
	right := ""
	if reviewer := reviewerShortLabel(finding.Reviewer); reviewer != "" {
		right = subtleStyle.Render(reviewer)
	}
	room := width - lipgloss.Width(left) - lipgloss.Width(right) - 1
	left += fitInlineStyled(body, max(room, 8), valueStyle)
	return planLine(left, right, width)
}

// splitFindingCategory splits a leading bracketed category from the finding's
// body. Text without a category is returned whole.
func splitFindingCategory(text string) (string, string) {
	text = strings.TrimSpace(text)
	if !strings.HasPrefix(text, "[") {
		return "", text
	}
	end := strings.Index(text, "]")
	if end <= 1 {
		return "", text
	}
	body := strings.TrimSpace(text[end+1:])
	if body == "" {
		return "", text
	}
	return text[:end+1], body
}

// reviewerShortLabel shortens a finding's reviewer role for the right edge.
func reviewerShortLabel(reviewer string) string {
	reviewer = strings.TrimSpace(reviewer)
	if reviewer == "" {
		return ""
	}
	if rest, ok := strings.CutPrefix(reviewer, "reviewer "); ok {
		return "r" + rest
	}
	return reviewer
}

// stageBarNarrowWidth is the width below which the Stage bar drops the pipeline
// to the active step alone.
const stageBarNarrowWidth = 80

// pipelineStep is one node of the work-to-approve loop.
type pipelineStep struct {
	label string
	state chipState
}

// renderStageBlock draws the Stage bar and any live alert strip beneath it.
func (m *dashModel) renderStageBlock(width int) string {
	bar := m.renderStageBar(width)
	alert := m.renderAlert(width)
	switch {
	case bar == "":
		return alert
	case alert == "":
		return bar
	default:
		return bar + "\n" + alert
	}
}

// renderStageBar draws the current phase and task, the pipeline loop, the
// round, and the live stage timer directly under the header.
func (m *dashModel) renderStageBar(width int) string {
	if width < stageBarNarrowWidth {
		return m.renderNarrowStageBar(width)
	}
	left := subtleStyle.Render(m.stageContext()) + "  " + m.renderPipeline()
	right := subtleStyle.Render(m.stageMeta())
	return planLine(left, right, width)
}

// renderNarrowStageBar collapses the Stage bar to one active-step badge.
func (m *dashModel) renderNarrowStageBar(width int) string {
	context := m.stageShortContext()
	parts := []string{context}
	if step, ok := m.activePipelineStep(); ok {
		glyph, style := m.pipelineGlyph(step.state)
		parts = append(parts, style.Render(step.label+" "+glyph))
	}
	if elapsed := formatPlanDuration(m.stageElapsed()); elapsed != "" {
		parts = append(parts, elapsed)
	}
	if round := m.stageRound(); round != "" {
		parts = append(parts, "R"+strings.TrimPrefix(round, "Round "))
	}
	return subtleStyle.Render(fit(strings.Join(parts, " · "), width))
}

// stageContext names the run's position: the active phase and task, the phase
// activity, the final gate, or the closing wrap-up.
func (m *dashModel) stageContext() string {
	if m.finished && !m.stopped {
		return "Closing"
	}
	if m.inFinalGate() {
		return "Final gate"
	}
	total := m.phaseTotal()
	if total == 0 {
		return "Starting"
	}
	context := fmt.Sprintf("Phase %d/%d", m.phase, total)
	if m.phase <= 0 {
		context = fmt.Sprintf("Phase –/%d", total)
	}
	if task := m.stageTaskContext(); task != "" {
		context += " · " + task
	}
	return context
}

// stageShortContext is the narrow Stage bar's position badge.
func (m *dashModel) stageShortContext() string {
	if m.finished && !m.stopped {
		return "Closing"
	}
	if m.inFinalGate() {
		return "Gate"
	}
	total := m.phaseTotal()
	if total == 0 || m.phase <= 0 {
		return "Starting"
	}
	context := fmt.Sprintf("P%d/%d", m.phase, total)
	return context
}

// phaseTotal is the view's phase count, falling back to the live position.
func (m *dashModel) phaseTotal() int {
	if m.runView != nil && len(m.runView.Phases) > 0 {
		return len(m.runView.Phases)
	}
	return max(m.phase, 0)
}

// stageTaskContext names the active task or phase-level activity.
func (m *dashModel) stageTaskContext() string {
	if m.inFinalGate() {
		return ""
	}
	if phase := m.runViewPhase(m.phase); phase != nil {
		if phase.Activity != nil && phase.Activity.Kind != "" {
			kind := strings.ToLower(phase.Activity.Kind)
			switch {
			case strings.Contains(kind, "handoff"):
				return "Handoff"
			case strings.Contains(kind, "review"):
				return "Phase review"
			default:
				return "Phase work"
			}
		}
		if phase.TasksTotal > 0 {
			task := m.task
			if task <= 0 {
				task = phase.TasksDone
			}
			return fmt.Sprintf("Task %d/%d", task, phase.TasksTotal)
		}
	}
	if m.task > 0 {
		return fmt.Sprintf("Task %d", m.task)
	}
	return ""
}

// inFinalGate reports whether the run has reached the whole-change gate.
func (m *dashModel) inFinalGate() bool {
	return m.runView != nil && m.runView.Final != nil && m.runView.Final.Stage != ""
}

// renderPipeline draws the work-to-approve loop with each step's state.
func (m *dashModel) renderPipeline() string {
	steps := m.pipelineSteps()
	parts := make([]string, 0, len(steps))
	for _, step := range steps {
		glyph, style := m.pipelineGlyph(step.state)
		parts = append(parts, style.Render(step.label+" "+glyph))
	}
	return strings.Join(parts, subtleStyle.Render(" → "))
}

// pipelineSteps maps the current stage onto the five loop nodes.
func (m *dashModel) pipelineSteps() []pipelineStep {
	steps := []pipelineStep{
		{label: "Work", state: chipPending},
		{label: "Verify", state: chipPending},
		{label: "Review", state: chipPending},
		{label: "Fix", state: chipPending},
		{label: "Approve", state: chipPending},
	}
	doneThrough := func(index int) {
		for i := 0; i <= index && i < len(steps); i++ {
			steps[i].state = chipDone
		}
	}
	if m.stopped {
		index := stageStepIndex(m.failedStage)
		if m.failedStage == stageWorker && m.changesRequested {
			index = 3
		}
		doneThrough(index - 1)
		steps[index].state = chipFailed
		return steps
	}
	switch m.stage {
	case stageWorker:
		if m.changesRequested {
			doneThrough(1)
			steps[2].state = chipFailed
			steps[3].state = chipActive
		} else {
			steps[0].state = chipActive
		}
	case stageVerify:
		doneThrough(0)
		steps[1].state = chipActive
	case stageReview:
		doneThrough(1)
		if m.changesRequested {
			steps[3].state = chipDone
		}
		steps[2].state = chipActive
	case stageApproved, stageHandoff:
		doneThrough(3)
		steps[4].state = chipDone
	case stageFailed:
		steps[0].state = chipFailed
	}
	if m.finished && !m.stopped {
		doneThrough(4)
	}
	return steps
}

// stageStepIndex maps a pipeline stage onto its step index.
func stageStepIndex(s stage) int {
	switch s {
	case stageVerify:
		return 1
	case stageReview:
		return 2
	case stageHandoff, stageApproved:
		return 4
	default:
		return 0
	}
}

// activePipelineStep returns the step the run is working on.
func (m *dashModel) activePipelineStep() (pipelineStep, bool) {
	steps := m.pipelineSteps()
	for _, step := range steps {
		if step.state == chipActive || step.state == chipFailed || step.state == chipChanges {
			return step, true
		}
	}
	return pipelineStep{}, false
}

// pipelineGlyph maps a step state to its glyph and style.
func (m *dashModel) pipelineGlyph(state chipState) (string, lipgloss.Style) {
	switch state {
	case chipActive:
		return spinnerFrame(m.frame), selectedStyle
	case chipDone:
		return "✓", okStyle
	case chipFailed:
		return "✗", failStyle
	case chipChanges:
		return "↺", warnStyle
	case chipReused:
		return "↺", okStyle
	default:
		return "○", subtleStyle
	}
}

// stageMeta is the right edge of the Stage bar: round and live elapsed time.
func (m *dashModel) stageMeta() string {
	parts := make([]string, 0, 2)
	if round := m.stageRound(); round != "" {
		parts = append(parts, round)
	}
	parts = append(parts, formatPlanDuration(m.stageElapsed()))
	return strings.Join(parts, " · ")
}

// stageRound names the current round from the gate or the task cursor.
func (m *dashModel) stageRound() string {
	if m.inFinalGate() {
		gate := m.runView.Final
		switch {
		case gate.MaxRounds > 0 && gate.Round > 0:
			return fmt.Sprintf("Round %d/%d", gate.Round, gate.MaxRounds)
		case gate.Round > 0:
			return fmt.Sprintf("Round %d", gate.Round)
		default:
			return ""
		}
	}
	if m.round <= 0 {
		return ""
	}
	if m.maxRounds > 0 {
		return fmt.Sprintf("Round %d/%d", m.round, m.maxRounds)
	}
	return fmt.Sprintf("Round %d", m.round)
}

// renderAlert draws the newest actionable warning as one strip.
func (m *dashModel) renderAlert(width int) string {
	text := strings.TrimSpace(m.alertBanner)
	if text == "" {
		return ""
	}
	return warnStyle.Render(fit("⚠ "+text, width))
}

// renderFinalGate draws the whole-change gate, expanding active stages with
// round progress, worker/reviewer context, and live check badges.
func (m *dashModel) renderFinalGate(width int) string {
	gate := m.runView.Final
	stage := gate.Stage
	if stage == "" {
		stage = "waiting"
	}
	stageLabel := "(" + stage + ")"
	active := isActiveFinalStage(gate.Stage)
	if active {
		switch {
		case gate.MaxRounds > 0:
			stageLabel = fmt.Sprintf("(%s Round %d/%d)", gate.Stage, max(gate.Round, 1), gate.MaxRounds)
		case gate.Round > 0:
			stageLabel = fmt.Sprintf("(%s Round %d)", gate.Stage, gate.Round)
		}
	}

	parts := make([]string, 0, len(gate.Reviewers)+2)
	for _, reviewer := range gate.Reviewers {
		parts = append(parts, m.roleDisplayName(reviewer))
	}
	if len(parts) > 0 {
		switch gate.ReviewersFrom {
		case orchestrate.FinalReviewersFromRun:
			parts = append(parts, "from run")
		case orchestrate.FinalReviewersFromPair:
			parts = append(parts, "from pair")
		}
	}
	if gate.Review != nil {
		parts = append(parts, "review "+gate.Review.Verdict)
	}

	suffix := ""
	if active || gate.Stage == orchestrate.GateStageApproved {
		suffix = "  " + stageLabel
	}
	if len(parts) > 0 {
		suffix += "  " + strings.Join(parts, " · ")
	}

	if gate.Stage == orchestrate.GateStageApproved {
		left := okStyle.Render("✓") + doneTextStyle.Render(" Final gate"+suffix)
		right := planTrailingCluster("", taskStatusCell(okStyle.Render("✓")+doneTextStyle.Render(" approved")))
		return planLine(left, right, width)
	}
	if !active {
		left := "○ Final gate" + suffix
		right := planTrailingCluster("", taskStatusCell("○ waiting"))
		return subtleStyle.Render(planLine(left, right, width))
	}

	usage := m.inFlight()
	elapsed, hasTime := m.taskElapsed()
	costText := "$—"
	if usage.HasCost {
		costText = formatPlanCost(usage.CostUSD)
	}
	durText := "0s"
	if hasTime {
		durText = formatPlanDuration(elapsed)
	}
	costDur := subtleStyle.Render(planCostDur(costText, true, durText, true))
	status := spinnerFrame(m.frame) + " " + gate.Stage
	gateStatusStyle := labelStyle
	if gate.Stage == orchestrate.GateStageVerify || gate.Stage == orchestrate.GateStageFix {
		gateStatusStyle = warnStyle
	}
	statusCell := taskStatusCell(gateStatusStyle.Render(status))
	right := planTrailingCluster(costDur, statusCell)
	head := planLine(labelStyle.Render("▸ ")+activeTextStyle.Render("Final gate"+suffix), right, width)
	detail := m.renderFinalGateDetail(gate, width)
	if detail == "" {
		return head
	}
	return head + "\n" + detail
}

func isActiveFinalStage(stage string) bool {
	return stage == orchestrate.GateStageVerify ||
		stage == orchestrate.GateStageFix ||
		stage == orchestrate.GateStageReview ||
		stage == orchestrate.GateStageResync
}

// renderFinalGateDetail draws the worker/reviewer context and live check badges
// beneath an active Final Gate row.
func (m *dashModel) renderFinalGateDetail(gate *runview.FinalGate, width int) string {
	chips := make([]string, 0, 2)
	workerState := chipDone
	if gate.Stage == orchestrate.GateStageFix {
		workerState = chipActive
	}
	chips = append(chips, m.chip(m.finalGateWorkerLabel(gate.Stage), workerState, "◉"))

	if len(gate.Reviewers) > 0 || len(m.agents) > 1 {
		switch gate.Stage {
		case orchestrate.GateStageReview:
			chips = append(chips, m.chip(m.finalGateReviewerLabel(gate), m.finalGateReviewChipState(), "◉"))
		case orchestrate.GateStageFix:
			if m.changesRequested || (gate.Review != nil && !gate.Review.Approved) {
				chips = append(chips, m.chip("reviewers", chipChanges, "◉"))
			} else {
				chips = append(chips, m.chip(m.finalGateReviewerLabel(gate), chipPending, "◉"))
			}
		default:
			chips = append(chips, m.chip(m.finalGateReviewerLabel(gate), chipPending, "◉"))
		}
	}

	segments := []string{strings.Join(chips, " ")}
	if checks := m.finalGateChecks(gate); len(checks) > 0 {
		badges := make([]string, 0, len(checks))
		for _, check := range checks {
			badges = append(badges, m.finalCheckBadge(check))
		}
		segments = append(segments, strings.Join(badges, " "))
	}

	return fit(subtleStyle.Render("    └─ ")+strings.Join(segments, "  "), width)
}

func (m *dashModel) finalGateWorkerLabel(stage string) string {
	if len(m.agents) > 0 {
		if stage == orchestrate.GateStageFix {
			if doing := stripWorktreeRoot(m.agents[0].doing, m.worktree); doing != "" {
				return "worker · " + doing
			}
		}
		if role := m.agents[0].role.String(); role != "" {
			return "worker · " + role
		}
	}
	return "worker"
}

func (m *dashModel) finalGateReviewerLabel(gate *runview.FinalGate) string {
	switch {
	case len(gate.Reviewers) == 1:
		return "reviewer · " + gate.Reviewers[0].String()
	case len(gate.Reviewers) > 1:
		return fmt.Sprintf("reviewers (%d)", len(gate.Reviewers))
	case len(m.agents) > 1:
		return fmt.Sprintf("reviewers (%d)", len(m.agents)-1)
	default:
		return "reviewers"
	}
}

func (m *dashModel) finalGateReviewChipState() chipState {
	for _, agent := range m.agents[1:] {
		if agent.state == orchestrate.AgentFailed {
			return chipFailed
		}
	}
	return chipActive
}

func (m *dashModel) finalGateChecks(gate *runview.FinalGate) []orchestrate.CheckState {
	if m.stage == stageVerify && m.checksLive {
		return m.checks
	}
	if len(gate.Checks) > 0 {
		return gate.Checks
	}
	return m.activeChecks()
}

func (m *dashModel) finalCheckBadge(check orchestrate.CheckState) string {
	switch check.State {
	case orchestrate.CheckPassed:
		if check.Reused {
			return okStyle.Render("[↺ " + check.Name + "]")
		}
		return okStyle.Render("[✓ " + check.Name + "]")
	case orchestrate.CheckFailed:
		return failStyle.Render("[✗ " + check.Name + "]")
	case orchestrate.CheckRunning:
		return warnStyle.Render("[" + spinnerFrame(m.frame) + " " + check.Name + "]")
	case orchestrate.CheckSkipped:
		return subtleStyle.Render("[– " + check.Name + "]")
	default:
		return subtleStyle.Render("[○ " + check.Name + "]")
	}
}

// changeRatings returns the change's effective complexity and risk from the view.
func (m *dashModel) changeRatings() change.Ratings {
	if m.runView == nil {
		return change.Ratings{}
	}
	return m.runView.Ratings
}

// phaseRatings returns one phase's complexity and risk as a Ratings pair.
func phaseRatings(phase runview.Phase) change.Ratings {
	return change.Ratings{
		Complexity: phase.Complexity,
		Risk:       phase.Risk,
	}
}

// runViewPhase returns the view phase with the given number, or nil when the
// view does not have it.
func (m *dashModel) runViewPhase(number int) *runview.Phase {
	if m.runView == nil {
		return nil
	}
	for i := range m.runView.Phases {
		if m.runView.Phases[i].Number == number {
			return &m.runView.Phases[i]
		}
	}
	return nil
}

// currentPhaseIndex finds the run's phase in the view, or -1 when the view is
// stale enough to no longer name it.
func (m *dashModel) currentPhaseIndex() int {
	if m.runView == nil {
		return -1
	}
	for i, phase := range m.runView.Phases {
		if phase.Number == m.phase {
			return i
		}
	}
	return -1
}

const (
	planCostWidth   = 7
	planDurWidth    = 7
	planStatusWidth = 15
)

// planCostDur formats cost and duration into fixed-width right-aligned cells.
func planCostDur(cost string, hasCost bool, dur string, hasDur bool) string {
	if !hasCost && !hasDur {
		return ""
	}
	costText := ""
	if hasCost {
		costText = cost
	}
	durText := ""
	if hasDur {
		durText = dur
	}
	return fmt.Sprintf("%*s · %*s", planCostWidth, costText, planDurWidth, durText)
}

// planTrailingCluster joins the cost/duration cell and status cell with a fixed gap.
func planTrailingCluster(costDur, statusCell string) string {
	if costDur == "" {
		return statusCell
	}
	if statusCell == "" {
		return costDur
	}
	return costDur + "  " + statusCell
}

// planCostDurFromUsage renders a usage total as the fixed cost/duration cell.
func planCostDurFromUsage(usage orchestrate.Usage) string {
	costText, hasCost := "", false
	if usage.HasCost {
		costText, hasCost = formatPlanCost(usage.CostUSD), true
	}
	durText, hasDur := "", false
	if usage.DurationMS > 0 {
		durText, hasDur = formatPlanDuration(time.Duration(usage.DurationMS)*time.Millisecond), true
	}
	return planCostDur(costText, hasCost, durText, hasDur)
}

// phaseCluster renders a phase's saved spend and time.
func (m *dashModel) phaseCluster(phase runview.Phase, current bool) string {
	if !current && phase.State == runview.PhaseQueued {
		return ""
	}
	if !current && phase.Usage.Empty() {
		return ""
	}
	costText, hasCost := "", false
	switch {
	case phase.Usage.HasCost:
		costText, hasCost = formatPlanCost(phase.Usage.CostUSD), true
	case current:
		costText, hasCost = "$—", true
	}
	duration := time.Duration(phase.Usage.DurationMS) * time.Millisecond
	durText, hasDur := "", false
	switch {
	case phase.Usage.DurationMS > 0:
		durText, hasDur = formatPlanDuration(duration), true
	case current:
		durText, hasDur = "0s", true
	}
	cadence := ""
	if current && phase.Cadence != "" {
		hasReviewers := m.runView.Final != nil && len(m.runView.Final.Reviewers) > 0
		cadence = orchestrate.ReviewLabel(phase.Cadence, hasReviewers)
	}
	return planTrailingCluster(
		planCostDur(costText, hasCost, durText, hasDur),
		taskStatusCell(cadence),
	)
}

// renderPhaseTasks folds the active phase's completed tasks into one quiet
// line and shows only the active or next task as a short numbered summary.
func (m *dashModel) renderPhaseTasks(phase runview.Phase, width int) []string {
	index := m.planTaskIndex(phase)
	if index <= 0 {
		return nil
	}
	lines := make([]string, 0, 2)
	if fold := m.renderDoneTaskFold(phase, index); fold != "" {
		lines = append(lines, fold)
	}
	lines = append(lines, m.renderPlanTask(phase, index, width))
	return lines
}

// planTaskIndex picks the task the active phase should show: the live cursor,
// else the first unfinished task, else the last task.
func (m *dashModel) planTaskIndex(phase runview.Phase) int {
	if len(phase.Tasks) == 0 {
		return 0
	}
	if phase.Number == m.phase && m.task > 0 && m.task <= len(phase.Tasks) {
		return m.task
	}
	for i, task := range phase.Tasks {
		if !task.Done {
			return i + 1
		}
	}
	return len(phase.Tasks)
}

// renderDoneTaskFold summarizes the completed tasks before the active one.
func (m *dashModel) renderDoneTaskFold(phase runview.Phase, active int) string {
	positions := make([]int, 0, len(phase.Tasks))
	usage := orchestrate.Usage{}
	for i := 0; i < active-1 && i < len(phase.Tasks); i++ {
		task := phase.Tasks[i]
		if !task.Done {
			continue
		}
		positions = append(positions, i+1)
		usage = usage.Add(task.Usage)
	}
	if len(positions) == 0 {
		return ""
	}
	parts := []string{"✓ " + compactTaskRange(positions) + " done"}
	if usage.HasCost {
		parts = append(parts, formatPlanCost(usage.CostUSD))
	}
	if usage.DurationMS > 0 {
		parts = append(parts, formatPlanDuration(time.Duration(usage.DurationMS)*time.Millisecond))
	}
	return "  " + doneTextStyle.Render(strings.Join(parts, " · "))
}

// compactTaskRange words a set of task numbers, collapsing a contiguous run.
func compactTaskRange(positions []int) string {
	if len(positions) == 0 {
		return ""
	}
	contiguous := true
	for i, position := range positions {
		if position != positions[0]+i {
			contiguous = false
			break
		}
	}
	if contiguous {
		if len(positions) == 1 {
			return strconv.Itoa(positions[0])
		}
		return fmt.Sprintf("%d–%d", positions[0], positions[len(positions)-1])
	}
	parts := make([]string, 0, len(positions))
	for _, position := range positions {
		parts = append(parts, strconv.Itoa(position))
	}
	return strings.Join(parts, ",")
}

// shortTaskText keeps a plan row to its first clause so one task never wraps.
func shortTaskText(text string) string {
	text = strings.TrimSpace(text)
	for _, separator := range []string{". ", "; ", ": "} {
		if index := strings.Index(text, separator); index >= 12 {
			return strings.TrimSpace(text[:index])
		}
	}
	return text
}

// renderPlanTask draws the active or next task as one numbered line.
func (m *dashModel) renderPlanTask(phase runview.Phase, index, width int) string {
	task := phase.Tasks[index-1]
	current := phase.Number == m.phase && index == m.task
	status, style := m.taskStatus(task.Done, current)
	right := ""
	if task.Done || current {
		duration, cost, hasTime, hasCost := m.taskTotals(task, current)
		costText, showCost := "", false
		switch {
		case hasCost:
			costText, showCost = formatPlanCost(cost), true
		case current:
			costText, showCost = "$—", true
		}
		durText, showDur := "", false
		switch {
		case hasTime:
			durText, showDur = formatPlanDuration(duration), true
		case current:
			durText, showDur = "0s", true
		}
		if costDur := planCostDur(costText, showCost, durText, showDur); costDur != "" {
			if task.Done {
				right = doneTextStyle.Render(costDur)
			} else {
				right = subtleStyle.Render(costDur)
			}
		}
	}
	rightCluster := planTrailingCluster(right, taskStatusCell(style.Render(status)))
	prefix := fmt.Sprintf("  %d. ", index)
	room := width - lipgloss.Width(prefix) - lipgloss.Width(rightCluster) - 2
	text := fitInlineStyled(shortTaskText(task.Text), max(room, 12), style)
	return planLine(style.Render(prefix)+text, rightCluster, width)
}

// taskStatusCell right-aligns a styled state inside the fixed status column.
func taskStatusCell(status string) string {
	pad := max(planStatusWidth-lipgloss.Width(status), 0)
	return strings.Repeat(" ", pad) + status
}

// taskTotals returns a task's time and spend. A finished task uses the usage
// saved with its checkpoint; the current task uses the cursor's open window and
// its turn clock.
func (m *dashModel) taskTotals(task runview.Task, current bool) (time.Duration, float64, bool, bool) {
	if current && !task.Done {
		usage := m.inFlight()
		elapsed, hasTime := m.taskElapsed()
		return elapsed, usage.CostUSD, hasTime, usage.HasCost
	}
	return time.Duration(task.Usage.DurationMS) * time.Millisecond, task.Usage.CostUSD,
		task.Usage.DurationMS > 0, task.Usage.HasCost
}

// inFlight returns the cursor's open usage window for the current task. A
// parallel group keeps it on the lane cursor instead of the run cursor.
func (m *dashModel) inFlight() orchestrate.Usage {
	if m.runView == nil {
		return orchestrate.Usage{}
	}
	for _, lane := range m.runView.Lanes {
		if lane.Phase == m.phase && lane.Task == m.task {
			return lane.InFlight
		}
	}
	return m.runView.InFlight
}

// taskStatus labels a task and styles it.
func (m *dashModel) taskStatus(done, current bool) (string, lipgloss.Style) {
	switch {
	case done:
		return "✓ complete", okStyle
	case current && m.stopped:
		return "! stopped", failStyle
	case current:
		return spinnerFrame(m.frame) + " working", labelStyle
	default:
		return "○ waiting", subtleStyle
	}
}

// taskCount renders a task count with the right singular or plural noun.
func taskCount(count int) string {
	if count == 1 {
		return "1 task"
	}
	return fmt.Sprintf("%d tasks", count)
}

// planLine right-aligns a totals cluster and fits the line to the frame.
func planLine(left, right string, width int) string {
	if right == "" {
		return fit(left, width)
	}
	room := width - lipgloss.Width(right) - 1
	if room < 1 {
		return fit(left+" "+right, width)
	}
	left = fit(left, room)
	gap := max(width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return left + strings.Repeat(" ", gap) + right
}

// formatPlanDuration renders a task or phase time the way the run log does.
func formatPlanDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm%ds", int(d/time.Minute), int((d%time.Minute)/time.Second))
	default:
		return fmt.Sprintf("%dh%dm", int(d/time.Hour), int((d%time.Hour)/time.Minute))
	}
}

// pipelineLine draws the worker to approved handoff beneath the active task.
func (m *dashModel) pipelineLine(indent string, width int) string {
	header := "└─ Pipeline"
	if m.maxRounds > 1 {
		header += fmt.Sprintf(" (Round %d/%d)", max(m.round, 1), m.maxRounds)
	}
	if m.verifyFails > 0 {
		header += fmt.Sprintf(" (Verify %d/%d)", m.verifyFails, m.maxVerifyFails)
	}
	header += ": "

	chips := []string{
		m.chip("worker", m.stageState(stageWorker), "◉"),
		m.chip(m.verifyLabel(), m.verifyState(), "✓"),
		m.chip(m.reviewLabel(), m.reviewState(), "◉"),
		m.chip("approved", m.approvedState(), "★"),
	}
	var b strings.Builder
	b.WriteString(indent)
	b.WriteString(subtleStyle.Render(header))
	for i, chip := range chips {
		if i > 0 {
			b.WriteString(m.connector(i - 1))
		}
		b.WriteString(chip)
	}
	return fit(b.String(), width)
}

// reworking reports whether reviewers sent the task back to the worker and a
// fresh round is underway. The pipeline flips its arrows so the loopback reads
// left instead of right.
func (m *dashModel) reworking() bool {
	return m.changesRequested && m.round > 1 && !m.finished && !m.stopped
}

// connector draws one pipeline arrow, animating when a packet is passing. A
// rework round reverses the arrow so the reviewer loopback is visible.
func (m *dashModel) connector(index int) string {
	base := subtleStyle.Render(" ──▸ ")
	frames := []string{" ◆──▸ ", " ─◆─▸ ", " ──◆▸ ", " ──▸◆ "}
	if m.reworking() {
		base = subtleStyle.Render(" ◀── ")
		frames = []string{" ◀──◆ ", " ◀─◆─ ", " ◀◆── ", " ◆◀── "}
	}
	if m.passing != index {
		return base
	}
	frame := int(m.now().Sub(m.passingAt)/(120*time.Millisecond)) % len(frames)
	return barStyle.Render(frames[frame])
}

// chip renders one pipeline stage as a bracket node.
func (m *dashModel) chip(label string, state chipState, icon string) string {
	switch state {
	case chipActive:
		icon = spinnerFrame(m.frame)
		return selectedStyle.Render("[" + icon + " " + label + "]")
	case chipDone:
		return okStyle.Render("[✓ " + label + "]")
	case chipReused:
		return okStyle.Render("[↺ " + label + "]")
	case chipFailed:
		return failStyle.Render("[✗ " + label + "]")
	case chipChanges:
		return warnStyle.Render("[↺ changes requested]")
	case chipWaiting:
		return warnStyle.Render("[" + icon + " " + label + "]")
	default:
		return subtleStyle.Render("[○ " + label + "]")
	}
}

// chipState is how a stage looks.
type chipState int

const (
	chipPending chipState = iota
	chipActive
	chipDone
	chipReused
	chipFailed
	chipWaiting
	chipChanges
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
		if m.verifyReused() {
			return chipReused
		}
		return chipDone
	}
	if m.stage == stageVerify {
		return chipActive
	}
	return chipPending
}

// verifyReused reports whether the current check rows include a pass the gate
// reused, so the pipeline marks the verify with ↺.
func (m *dashModel) verifyReused() bool {
	for _, check := range m.checks {
		if check.Reused {
			return true
		}
	}
	return false
}

// reviewLabel names the reviewer stage and keeps the skipped count in view.
func (m *dashModel) reviewLabel() string {
	if m.skippedReviews == 0 {
		return "reviewers"
	}
	return fmt.Sprintf("reviewers · %d skipped", m.skippedReviews)
}

// reviewState maps the reviewer results to their chip.
func (m *dashModel) reviewState() chipState {
	if m.stopped {
		return chipFailed
	}
	if m.changesRequested && m.stage < stageReview {
		return chipChanges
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

// renderComponents draws the active worker, reviewer, and verify rows under a
// COMPONENTS header. It replaces the old AGENTS strip and its duplicate Σ gate
// row: round state lives on the Stage bar and open findings live in the Review
// Issues section.
func (m *dashModel) renderComponents(width int) string {
	return m.renderComponentStrip(width, -1)
}

// renderCompactComponents draws the same table with a row budget. A zero limit
// hides the table; a negative limit keeps every row.
func (m *dashModel) renderCompactComponents(width, limit int) string {
	if limit == 0 {
		return ""
	}
	return m.renderComponentStrip(width, limit)
}

// renderComponentStrip assembles the component rows. A tight limit keeps the
// verify row and failure tails, dropping agent rows first, then the COMPONENTS
// header, so a short terminal still reports a failing gate.
func (m *dashModel) renderComponentStrip(width, limit int) string {
	if len(m.agents) == 0 {
		return ""
	}
	roleWidth, modelWidth := m.agentColumnWidths()
	focused := m.focusIndex()
	agentRows := make([]string, 0, len(m.agents))
	for i, agent := range m.agents {
		agentRows = append(agentRows, m.renderAgentRow(agent, i == focused, roleWidth, modelWidth, width))
	}
	verifyRow, tail := m.renderVerifyComponent(width, roleWidth)
	header := activityDivider("COMPONENTS", "", width)

	if limit <= 0 {
		lines := make([]string, 0, 2+len(agentRows)+len(tail))
		lines = append(lines, header)
		lines = append(lines, agentRows...)
		lines = append(lines, verifyRow)
		lines = append(lines, tail...)
		return strings.Join(lines, "\n")
	}

	fixed := 2 + len(tail) // header, verify, failure tail
	if limit < fixed {
		return strings.Join(trimComponentStripFixed(header, verifyRow, tail, limit), "\n")
	}

	room := limit - fixed
	if room < len(agentRows) {
		if room <= 0 {
			agentRows = nil
		} else {
			hidden := len(agentRows) - room + 1
			agentRows = append(agentRows[:room-1], subtleStyle.Render(fmt.Sprintf("  +%d more", hidden)))
		}
	}

	lines := make([]string, 0, fixed+len(agentRows))
	lines = append(lines, header)
	lines = append(lines, agentRows...)
	lines = append(lines, verifyRow)
	lines = append(lines, tail...)
	return strings.Join(lines, "\n")
}

// trimComponentStripFixed keeps the verify row and as many failure tail lines
// as fit, adding the COMPONENTS header only when room remains.
func trimComponentStripFixed(header, verifyRow string, tail []string, limit int) []string {
	k := min(len(tail), max(limit-1, 0))
	lines := make([]string, 0, 1+k)
	if limit-1 > len(tail) {
		lines = append(lines, header)
	}
	lines = append(lines, verifyRow)
	lines = append(lines, tail[:k]...)
	if len(lines) > limit {
		lines = lines[:limit]
	}
	return lines
}

// componentStripMinRows is the components table's fixed row count: the
// COMPONENTS header, the verify row, and any failure tail lines. The panes
// reserve these rows before trimming the plan and lanes.
func (m *dashModel) componentStripMinRows() int {
	if len(m.agents) == 0 {
		return 0
	}
	rows := 2 // header, verify
	for _, check := range m.activeChecks() {
		if check.State == orchestrate.CheckFailed {
			rows += len(verifyTailRows(check.Tail))
		}
	}
	return rows
}

// agentColumnWidths measures the role and model columns so every component row
// lines up.
func (m *dashModel) agentColumnWidths() (int, int) {
	roleWidth, modelWidth := 0, 0
	for _, agent := range m.agents {
		roleWidth = max(roleWidth, lipgloss.Width(agentLabel(agent)))
		modelWidth = max(modelWidth, lipgloss.Width(m.agentRosterModel(agent)))
	}
	return roleWidth, modelWidth
}

// renderAgentRow draws one component as a single aligned row.
func (m *dashModel) renderAgentRow(
	agent agentCard,
	focused bool,
	roleWidth, modelWidth, width int,
) string {
	marker := "  "
	if focused && !m.opts.HostedAgents {
		marker = labelStyle.Render("▸ ")
	}
	left := stripGutter(marker+agentIndexColumn(agent, m.opts.HostedAgents)) +
		padRight(agentLabel(agent), roleWidth)
	if model := m.agentRosterModel(agent); model != "" {
		left += "  " + padRight(model, modelWidth)
	}
	right := m.agentRosterStatus(agent)
	if spark := agentSparkline(agent); spark != "" {
		right = barStyle.Render(spark) + "  " + right
	}
	if detail := m.agentRosterDetail(agent); detail != "" {
		// Keep the state and issue count on the right edge. Detail is the first
		// thing to go when the row would otherwise clip the live status.
		candidate := left + "  " + detail
		if lipgloss.Width(candidate)+2+lipgloss.Width(right) <= width {
			left = candidate
		}
	}
	if focused && !m.autoFollow && !m.opts.HostedAgents {
		left += " " + labelStyle.Render("★")
	}
	return planLine(left, right, width)
}

// stripGutterWidth is the shared left edge of every COMPONENTS table row: the
// cursor marker plus the three-cell hotkey column.
const stripGutterWidth = 5

// stripGutter pads a row's leading symbol out to the shared role column so
// agent, verify, and gate rows line up.
func stripGutter(symbol string) string {
	return padRight(symbol, stripGutterWidth)
}

// agentIndexColumn keeps the hotkey column even when the hosted layout drops
// the numbers.
func agentIndexColumn(agent agentCard, hosted bool) string {
	if hosted {
		return "   "
	}
	return fmt.Sprintf("%d  ", agent.index+1)
}

// agentRosterModel resolves an agent's model name for the roster row.
func (m *dashModel) agentRosterModel(agent agentCard) string {
	return m.roleDisplayName(agent.role)
}

// roleDisplayName resolves one role's model to a human-readable display name,
// keeping agent rows and Final gate reviewers in one consistent format. A
// role's effort follows the model.
func (m *dashModel) roleDisplayName(role orchestrate.Role) string {
	model := m.opts.Catalog.ModelFor(role)
	if model == "" {
		switch {
		case role.Model != "":
			model = role.Model
		case role.Tier != "":
			model = role.Tier
		default:
			return RoleLabel(role)
		}
	}
	name := m.opts.Catalog.NameFor(role.Harness, model)
	if name == "" {
		name = parseModelID(model).plain()
	}
	return roleEffortLabel(name, shownEffort(role), plainSuffix)
}

// agentRosterDetail carries the quiet state a card used to show: the worker's
// step, phase context, and usage, or a reviewer's verdict pills and usage.
func (m *dashModel) agentRosterDetail(agent agentCard) string {
	if agent.index != 0 {
		detail := m.verdictLine(agent)
		if usage := m.usageLine(agent); usage != "" {
			if detail != "" {
				detail += "  ·  "
			}
			detail += subtleStyle.Render(usage)
		}
		return detail
	}
	parts := make([]string, 0, 3)
	if step := m.workerStepLine(agent); step != "" {
		parts = append(parts, step)
	}
	if tasks := m.workerContextLine(); tasks != "" {
		parts = append(parts, subtleStyle.Render(tasks))
	}
	if usage := m.usageLine(agent); usage != "" {
		parts = append(parts, subtleStyle.Render(usage))
	}
	return strings.Join(parts, "  ·  ")
}

// agentRosterStatus words a component's live state for the row's right edge.
func (m *dashModel) agentRosterStatus(agent agentCard) string {
	status := m.componentStatus(agent)
	if agent.index > 0 && agent.issues > 0 {
		status += subtleStyle.Render(fmt.Sprintf(" · %d issues", agent.issues))
	}
	return status
}

// componentStatus names an agent's live state and, while it works, its turn
// duration. It keeps the components table to the words the design asks for.
func (m *dashModel) componentStatus(agent agentCard) string {
	switch agent.state {
	case orchestrate.AgentWorking:
		elapsed := max(m.now().Sub(agent.started), 0)
		return selectedStyle.Render(spinnerFrame(m.frame)+" working") +
			subtleStyle.Render(" "+formatPlanDuration(elapsed))
	case orchestrate.AgentPassed:
		if agent.index == 0 {
			return okStyle.Render("✓ done")
		}
		return okStyle.Render("✓ approved")
	case orchestrate.AgentFailed:
		if agent.index == 0 {
			return failStyle.Render("✗ failed")
		}
		return failStyle.Render("✗ changes")
	case orchestrate.AgentBlocked:
		return warnStyle.Render("! blocked · needs you")
	default:
		return subtleStyle.Render("○ idle")
	}
}

// agentSparkline returns the throughput window's bar, or "" when the agent has
// no usage yet.
func agentSparkline(agent agentCard) string {
	if agent.usage.Empty() && len(agent.throughput.samples) == 0 {
		return ""
	}
	return agent.throughput.render()
}

// renderVerifyComponent draws the verify row and any failed-check tails that
// belong directly beneath it. The right edge carries the live or completed
// verification duration, so the total time survives the move to review.
func (m *dashModel) renderVerifyComponent(width, roleWidth int) (string, []string) {
	checks := m.activeChecks()
	status, style := m.verifyStripState(checks)
	detail := "no checks yet"
	var passed, total int
	for _, check := range checks {
		total++
		switch check.State {
		case orchestrate.CheckPassed, orchestrate.CheckSkipped:
			passed++
		}
	}
	stale := m.stage == stageWorker && !m.checksLive && m.verify == ""
	checkDetail := ""
	if total > 0 {
		prefix := ""
		if stale {
			prefix = "last: "
		}
		detail = fmt.Sprintf("%s%d/%d checks", prefix, passed, total)
		if line := orchestrate.CheckLine(checks, m.now()); line != "" {
			checkDetail = line
		}
		if log := verifyLogName(checks); log != "" {
			if checkDetail != "" {
				checkDetail += " · " + log
			} else {
				detail += " · " + log
			}
		}
	}
	if m.verifyFails > 0 {
		budget := fmt.Sprintf("fails %d", m.verifyFails)
		if m.maxVerifyFails > 0 {
			budget = fmt.Sprintf("fails %d/%d", m.verifyFails, m.maxVerifyFails)
		}
		detail += " · " + budget
	}
	right := style.Render(m.verifyStatusText(status))
	baseLeft := stripGutter("─ ") + padRight("verify", roleWidth) + "  " + detail
	var tail []string
	if checkDetail != "" {
		inline := baseLeft + " · " + checkDetail
		if lipgloss.Width(inline)+2+lipgloss.Width(right) <= width {
			baseLeft = inline
		} else {
			indent := strings.Repeat(" ", stripGutterWidth)
			tail = append(tail, subtleStyle.Render(fit(indent+checkDetail, width)))
		}
	}
	row := planLine(baseLeft, right, width)

	for _, check := range checks {
		if check.State == orchestrate.CheckFailed {
			tail = append(tail, renderVerifyTail(check.Tail, width)...)
		}
	}
	return row, tail
}

// verifyStatusText words the verify row's state and appends its total duration.
func (m *dashModel) verifyStatusText(status string) string {
	elapsed, hasElapsed := m.verifyStageElapsed()
	duration := ""
	if hasElapsed {
		duration = " " + formatPlanDuration(elapsed)
	}
	switch status {
	case "running":
		return spinnerFrame(m.frame) + " running" + duration
	case "pass":
		return "✓ pass" + duration
	case "fail":
		return "✗ fail" + duration
	case "stopped":
		return "✗ stopped" + duration
	default:
		return "○ waiting"
	}
}

// verifyLogName picks the log path shown once per verify row so the compact
// strip keeps the log pointer the old Verification Gate block carried. It
// prefers the failing check, then a running one, then any check with a log,
// because the pointer matters most on a failure.
func verifyLogName(checks []orchestrate.CheckState) string {
	for _, state := range []string{orchestrate.CheckFailed, orchestrate.CheckRunning} {
		if log := firstCheckLog(checks, state); log != "" {
			return log
		}
	}
	return firstCheckLog(checks, "")
}

// firstCheckLog returns the base name of the first check log in state, or the
// first log of any state when state is empty.
func firstCheckLog(checks []orchestrate.CheckState, state string) string {
	for _, check := range checks {
		if state != "" && check.State != state {
			continue
		}
		if log := strings.TrimSpace(check.Log); log != "" {
			return filepath.Base(log)
		}
	}
	return ""
}

// gateSummary is reviewer convergence for the Focus Mode pipeline node.
type gateSummary struct {
	reviewers int
	approved  int
	failed    int
	working   int
	issues    int
}

// gateSummary folds every reviewer into one convergence breakdown.
func (m *dashModel) gateSummary() gateSummary {
	var summary gateSummary
	for _, agent := range m.agents[1:] {
		summary.reviewers++
		summary.issues += agent.issues
		switch agent.state {
		case orchestrate.AgentPassed:
			summary.approved++
		case orchestrate.AgentFailed, orchestrate.AgentBlocked:
			summary.failed++
		case orchestrate.AgentWorking:
			summary.working++
		}
	}
	return summary
}

// gateChipState maps reviewer convergence to a minimap node.
func (m *dashModel) gateChipState(summary gateSummary) chipState {
	switch {
	case m.stopped:
		return chipFailed
	case summary.reviewers == 0:
		if m.stage >= stageReview {
			return chipDone
		}
		return chipPending
	case summary.failed > 0 || m.changesRequested:
		return chipChanges
	case summary.approved == summary.reviewers:
		return chipDone
	case summary.approved+summary.failed > 0 || summary.working > 0 || m.stage >= stageReview:
		return chipActive
	default:
		return chipPending
	}
}

// verifyStripState maps the active check rows to the verify row's status word.
func (m *dashModel) verifyStripState(checks []orchestrate.CheckState) (string, lipgloss.Style) {
	if m.stopped {
		return "stopped", failStyle
	}
	var running, failed, passed, total int
	for _, check := range checks {
		total++
		switch check.State {
		case orchestrate.CheckFailed:
			failed++
		case orchestrate.CheckRunning:
			running++
		case orchestrate.CheckPassed, orchestrate.CheckSkipped:
			passed++
		}
	}
	switch {
	case failed > 0 || strings.HasPrefix(m.verify, "failed"):
		return "fail", failStyle
	case running > 0 || m.verify == "running" || m.stage == stageVerify:
		return "running", warnStyle
	case m.verify == "passed" || m.stage > stageVerify || (total > 0 && passed == total):
		return "pass", okStyle
	default:
		return "waiting", subtleStyle
	}
}

// workerStepLine formats the worker's current doing step or detail for the
// roster row.
func (m *dashModel) workerStepLine(agent agentCard) string {
	if doing := stripWorktreeRoot(agent.doing, m.worktree); doing != "" {
		return subtleStyle.Render("Step: ") + doing
	}
	if agent.detail != "" {
		return subtleStyle.Render(agent.detail)
	}
	return ""
}

// workerContextLine formats the active task and round context for the row.
func (m *dashModel) workerContextLine() string {
	if m.runView != nil && m.runView.Final != nil &&
		m.runView.Final.Stage != "" && m.runView.Final.Stage != orchestrate.GateStageApproved {
		ctx := "Final gate · " + m.runView.Final.Stage
		if m.runView.Final.MaxRounds > 0 && m.runView.Final.Round > 0 {
			ctx += fmt.Sprintf(" · round %d/%d", m.runView.Final.Round, m.runView.Final.MaxRounds)
		}
		return ctx
	}
	if m.phase == 0 && m.task == 0 {
		return ""
	}
	parts := make([]string, 0, 2)
	switch {
	case m.phase > 0 && m.task > 0:
		parts = append(parts, fmt.Sprintf("P%d T%d", m.phase, m.task))
	case m.task > 0:
		parts = append(parts, fmt.Sprintf("Task %d", m.task))
	case m.phase > 0:
		parts = append(parts, fmt.Sprintf("Phase %d", m.phase))
	}
	if m.maxRounds > 0 && m.round > 0 {
		roundStr := fmt.Sprintf("round %d/%d", m.round, m.maxRounds)
		if m.reworking() {
			roundStr += " (fixing)"
		}
		parts = append(parts, roundStr)
	} else if m.round > 0 {
		parts = append(parts, fmt.Sprintf("round %d", m.round))
	}
	return strings.Join(parts, " · ")
}

// verdictPillLimit keeps a long run's verdict history from crowding a row.
const verdictPillLimit = 6

// verdictPills draws a reviewer's recent task verdicts as bracket pills.
func (m *dashModel) verdictPills(agent agentCard) string {
	if agent.index <= 0 {
		return ""
	}
	var verdicts []taskVerdict
	if buffer, ok := m.inspectors[agent.index]; ok {
		verdicts = buffer.verdicts
	}
	if len(verdicts) > verdictPillLimit {
		verdicts = verdicts[len(verdicts)-verdictPillLimit:]
	}
	var b strings.Builder
	for _, verdict := range verdicts {
		if verdict.approved {
			b.WriteString(okStyle.Render("[✔]"))
		} else {
			b.WriteString(failStyle.Render("[✗]"))
		}
	}
	switch agent.state {
	case orchestrate.AgentWorking:
		b.WriteString(selectedStyle.Render("[" + spinnerFrame(m.frame) + "]"))
	case orchestrate.AgentBlocked:
		b.WriteString(warnStyle.Render("[!]"))
	}
	return b.String()
}

// verdictLine pairs the verdict pills with the task's issue count.
func (m *dashModel) verdictLine(agent agentCard) string {
	if agent.index <= 0 {
		return ""
	}
	findings := subtleStyle.Render(issueCount(agent.issues))
	pills := m.verdictPills(agent)
	if pills == "" {
		return findings
	}
	return pills + " " + findings
}

// usageLine formats an agent's token, cost, and speed totals.
func (m *dashModel) usageLine(agent agentCard) string {
	if agent.usage.Empty() {
		return ""
	}
	tokens := formatTokens(agent.usage.InputTokens+agent.usage.OutputTokens) + " tok"
	cost := "$—"
	if agent.usage.HasCost {
		cost = formatPlanCost(agent.usage.CostUSD)
	}
	return tokens + " · " + cost + " · " + formatSpeed(m.agentSpeed(agent))
}

// agentSpeed is output tokens per second of time spent working. Completed
// turns keep their duration; a working turn adds its elapsed time.
func (m *dashModel) agentSpeed(agent agentCard) float64 {
	seconds := agent.active.Seconds()
	if agent.state == orchestrate.AgentWorking && !agent.started.IsZero() {
		seconds += m.now().Sub(agent.started).Seconds()
	}
	if seconds <= 0 {
		return 0
	}
	return float64(agent.usage.OutputTokens) / seconds
}

// formatTokens shortens a token count for a roster row.
func formatTokens(tokens int) string {
	switch {
	case tokens >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(tokens)/1_000_000)
	case tokens >= 10_000:
		return fmt.Sprintf("%.0fk", float64(tokens)/1_000)
	case tokens >= 1_000:
		return fmt.Sprintf("%.1fk", float64(tokens)/1_000)
	default:
		return strconv.Itoa(tokens)
	}
}

// formatPlanCost keeps task and phase totals at cents, with more detail only
// for very small spends.
func formatPlanCost(cost float64) string {
	if cost >= 0.01 {
		return fmt.Sprintf("$%.2f", cost)
	}
	return fmt.Sprintf("$%.4f", cost)
}

// formatSpeed renders whole output tokens per second.
func formatSpeed(speed float64) string {
	return fmt.Sprintf("%.0f tok/s", speed)
}

// agentStatus renders the spinner and state for one agent.
func (m *dashModel) agentStatus(agent agentCard) string {
	switch agent.state {
	case orchestrate.AgentWorking:
		elapsed := m.now().Sub(agent.started).Round(time.Second)
		status := selectedStyle.Render(spinnerFrame(m.frame)+" working") + subtleStyle.Render(" "+elapsed.String())
		if agent.index == 0 && m.reworking() {
			status += " " + warnStyle.Render(fmt.Sprintf("(Round %d: Fixing)", m.round))
		}
		return status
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

// renderActivityLimit draws the newest log lines up to a fixed row budget.
func (m *dashModel) renderActivityLimit(width, limit int) string {
	lines := m.logs
	switch {
	case limit <= 0:
		lines = nil
	case len(lines) > limit:
		lines = lines[len(lines)-limit:]
	}
	right := ""
	if limit > 0 && len(m.logs) > limit {
		right = fmt.Sprintf("last %d of %d", limit, len(m.logs))
	}
	var b strings.Builder
	b.WriteString(activityDivider("Event Log", right, width))
	b.WriteByte('\n')
	if len(lines) == 0 {
		if limit > 0 {
			b.WriteString(subtleStyle.Render("  waiting for the first turn"))
			b.WriteByte('\n')
		}
		return b.String()
	}
	rows := make([]string, 0, len(lines))
	bodyWidth := max(width-20, 8)
	indent := strings.Repeat(" ", 20)
	for _, line := range lines {
		text := stripWorktreeRoot(line.text, m.worktree)
		if line.count > 1 {
			text = fmt.Sprintf("%s ×%d", text, line.count)
		}
		prefix := subtleStyle.Render(line.at.Format("15:04:05") + " ")
		tag := labelStyle.Render(fit(line.role, 10))
		if line.kind == harness.NoteWarn {
			wrapped := wrapInline("⚠ "+text, bodyWidth)
			for i, part := range wrapped {
				styled := warnStyle.Render(part)
				if i == 0 {
					rows = append(rows, prefix+tag+" "+styled)
				} else {
					rows = append(rows, indent+styled)
				}
			}
			continue
		}
		body := activityNote(line.kind, fit(text, bodyWidth))
		rows = append(rows, prefix+tag+" "+body)
	}
	if limit > 0 && len(rows) > limit {
		rows = rows[len(rows)-limit:]
	}
	for _, row := range rows {
		b.WriteString(row)
		b.WriteByte('\n')
	}
	return b.String()
}

// renderInspectorLimit draws the pinned identity and the newest stream lines up
// to a fixed row budget.
func (m *dashModel) renderInspectorLimit(width, limit int) string {
	index := m.focusIndex()
	right := ""
	if index >= 0 {
		if m.autoFollow {
			right = "★ following"
		} else {
			right = "[PINNED]"
		}
	}
	var b strings.Builder
	b.WriteString(activityDivider("Live Inspector", m.inspectorScrollLabel(right, index), width))
	b.WriteByte('\n')
	if limit <= 0 {
		return b.String()
	}
	if index < 0 {
		b.WriteString(subtleStyle.Render("  no agents"))
		b.WriteByte('\n')
		return b.String()
	}
	for _, line := range m.inspectorLines(index, width, limit, false) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

// inspectorLines keeps the focused agent's identity and verdicts pinned at the
// top, then shows the newest stream lines that fit. Focus Mode adds the full
// verdict breakdown to the pinned header.
func (m *dashModel) inspectorLines(index, width, limit int, focus bool) []string {
	if index < 0 || index >= len(m.agents) || limit <= 0 {
		return nil
	}
	header := m.inspectorHeaderLines(index, width, focus)
	if len(header) >= limit {
		return header[:limit]
	}
	stream := m.inspectorStream(index, width)
	room := limit - len(header)
	offset := 0
	if buffer, ok := m.inspectors[index]; ok && buffer != nil {
		offset = buffer.scrollOffset
	}
	lines := make([]string, 0, limit)
	lines = append(lines, header...)
	lines = append(lines, inspectorWindow(stream, room, offset)...)
	return lines[:min(len(lines), limit)]
}

// inspectorHeaderLines renders the identity and finding lines that stay above
// the scrollable stream.
func (m *dashModel) inspectorHeaderLines(index, width int, focus bool) []string {
	if index < 0 || index >= len(m.agents) {
		return nil
	}
	agent := m.agents[index]
	identity := agentLabel(agent) + " · " + RoleLabel(agent.role) + " · " + m.agentStatus(agent)
	lines := []string{fit(identity, width)}
	if gate := m.verifyGateBlock(width); len(gate) > 0 {
		lines = append(lines, gate...)
	}
	if agent.index <= 0 {
		return lines
	}
	if !focus {
		return append(lines, fit(m.verdictLine(agent), width))
	}
	lines = append(lines, subtleStyle.Render(fit(fmt.Sprintf(
		"issues %d · reviewed %d · %d approved",
		agent.issues, agent.reviews, agent.approvals,
	), width)))
	return append(lines, m.verdictBreakdown(index, width)...)
}

const verifyTailMaxLines = 6

// verifyGateBlock renders the Verification Gate header block at the top of the
// Live Inspector while verification is running or any active check is running
// or failed.
func (m *dashModel) verifyGateBlock(width int) []string {
	checks := m.activeChecks()
	if m.stage != stageVerify && !hasRunningOrFailedCheck(checks) {
		return nil
	}
	lines := []string{labelStyle.Render(fit("Verification Gate", width))}
	if len(checks) == 0 {
		return append(lines, "  "+warnStyle.Render("●")+" "+subtleStyle.Render("running"))
	}
	now := m.now()
	for _, check := range checks {
		lines = append(lines, renderVerifyCheckRow(check, now, width))
		if check.State == orchestrate.CheckFailed {
			lines = append(lines, renderVerifyTail(check.Tail, width)...)
		}
	}
	return lines
}

func renderVerifyCheckRow(check orchestrate.CheckState, now time.Time, width int) string {
	glyph, style := verifyCheckGlyph(check.State)
	meta := make([]string, 0, 2)
	if timing := verifyCheckTiming(check, now); timing != "" {
		meta = append(meta, timing)
	}
	if log := strings.TrimSpace(check.Log); log != "" {
		meta = append(meta, filepath.Base(log))
	}
	name := check.Name
	if len(meta) > 0 {
		name += "  " + subtleStyle.Render(strings.Join(meta, "  "))
	}
	return fit("  "+style.Render(glyph)+" "+name, width)
}

// verifyTailRows trims a failure tail's blank lines and keeps its last
// verifyTailMaxLines rows. The strip's reserved height and the rendered tail
// both read this, so the row budget cannot drift from what is drawn.
func verifyTailRows(tail string) []string {
	tail = strings.TrimSpace(tail)
	if tail == "" {
		return nil
	}
	raw := strings.Split(tail, "\n")
	trimmed := make([]string, 0, len(raw))
	for _, line := range raw {
		if s := strings.TrimRight(line, "\r"); s != "" {
			trimmed = append(trimmed, s)
		}
	}
	if len(trimmed) > verifyTailMaxLines {
		trimmed = trimmed[len(trimmed)-verifyTailMaxLines:]
	}
	return trimmed
}

func renderVerifyTail(tail string, width int) []string {
	rows := verifyTailRows(tail)
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		lines = append(lines, failStyle.Render(fit("    "+row, width)))
	}
	return lines
}

func verifyCheckGlyph(state string) (string, lipgloss.Style) {
	switch state {
	case orchestrate.CheckRunning:
		return "●", warnStyle
	case orchestrate.CheckPassed:
		return "✓", okStyle
	case orchestrate.CheckFailed:
		return "✗", failStyle
	case orchestrate.CheckSkipped:
		return "–", subtleStyle
	default:
		return "○", subtleStyle
	}
}

func verifyCheckTiming(check orchestrate.CheckState, now time.Time) string {
	switch check.State {
	case orchestrate.CheckRunning:
		started, err := time.Parse(time.RFC3339, check.StartedAt)
		if err != nil || now.IsZero() {
			return ""
		}
		return shortVerifyDuration(max(now.Sub(started), 0))
	case orchestrate.CheckPassed, orchestrate.CheckFailed:
		if check.Reused {
			return "reused"
		}
		return shortVerifyDuration(time.Duration(check.DurationMS) * time.Millisecond)
	default:
		return ""
	}
}

func shortVerifyDuration(d time.Duration) string {
	if d < time.Second {
		return "0s"
	}
	return d.Round(time.Second).String()
}

// verdictBreakdownLimit keeps the pinned verdict history from crowding the
// stream out of a short Focus Mode pane.
const verdictBreakdownLimit = 5

// verdictBreakdown lists a reviewer's recent decisions with their findings.
func (m *dashModel) verdictBreakdown(index, width int) []string {
	buffer, ok := m.inspectors[index]
	if !ok || buffer == nil || len(buffer.verdicts) == 0 {
		return []string{subtleStyle.Render(fit("verdicts none yet", width))}
	}
	verdicts := buffer.verdicts
	if len(verdicts) > verdictBreakdownLimit {
		verdicts = verdicts[len(verdicts)-verdictBreakdownLimit:]
	}
	lines := make([]string, 0, len(verdicts)+1)
	lines = append(lines, subtleStyle.Render(fit("verdicts", width)))
	for _, verdict := range verdicts {
		glyph := okStyle.Render("✔")
		if !verdict.approved {
			glyph = failStyle.Render("✗")
		}
		task := "task"
		if verdict.task > 0 {
			task = fmt.Sprintf("task %d", verdict.task)
		}
		text := fmt.Sprintf("%s · round %d · %s",
			task, verdict.round, issueCount(verdict.issues))
		lines = append(lines, "  "+glyph+" "+subtleStyle.Render(fit(text, max(width-5, 1))))
		lines = append(lines, verdictDetailLines(verdict, width)...)
	}
	return lines
}

// verdictDetailLines renders the reviewer's intent, good notes, and issues
// under one verdict history entry.
func verdictDetailLines(verdict taskVerdict, width int) []string {
	lines := make([]string, 0, len(verdict.good)+len(verdict.items)+1)
	if intent := strings.TrimSpace(verdict.intent); intent != "" {
		lines = append(lines, subtleStyle.Render(fit("    intent "+intent, width)))
	}
	for _, good := range verdict.good {
		lines = append(lines, subtleStyle.Render(fit("    good - "+good, width)))
	}
	for _, item := range verdict.items {
		lines = append(lines, subtleStyle.Render(fit("    bad - "+item, width)))
	}
	return lines
}

// inspectorWindow picks the visible slice of stream lines. Offset counts back
// from the newest line, so zero follows the stream and a positive offset reads
// older output.
func inspectorWindow(stream []string, room, offset int) []string {
	if room <= 0 || len(stream) == 0 {
		return nil
	}
	offset = min(max(offset, 0), max(len(stream)-room, 0))
	end := len(stream) - offset
	start := max(end-room, 0)
	return stream[start:end]
}

// inspectorScrollLabel adds the clamped scroll position to the divider.
func (m *dashModel) inspectorScrollLabel(label string, index int) string {
	if index < 0 {
		return label
	}
	offset := m.clampedScrollOffset(index)
	if offset <= 0 {
		return label
	}
	scroll := fmt.Sprintf("↑%d", offset)
	if label == "" {
		return scroll
	}
	return label + " · " + scroll
}

// clampedScrollOffset keeps a stored offset honest after a resize or after
// eviction shortens the focused agent's stream.
func (m *dashModel) clampedScrollOffset(index int) int {
	buffer, ok := m.inspectors[index]
	if !ok || buffer == nil {
		return 0
	}
	return min(max(buffer.scrollOffset, 0), m.maxInspectorScroll(index))
}

// inspectorViewport returns the focused pane's stream width and visible line
// count for the current layout, so scrolling can clamp to the stream.
func (m *dashModel) inspectorViewport(index int) (int, int) {
	if m.compactViewport() {
		return m.compactInspectorViewport(index)
	}
	if m.view == viewFocus {
		_, width := m.focusPaneWidths()
		limit := max(m.focusBodyHeight()-1, 0)
		visible := max(limit-len(m.inspectorHeaderLines(index, width, true)), 0)
		return width, visible
	}
	_, rightWidth := m.masterDetailWidths()
	limit := max(m.overviewBodyHeight()-1, 0)
	visible := max(limit-len(m.inspectorHeaderLines(index, rightWidth, false)), 0)
	return rightWidth, visible
}

// compactInspectorViewport reports the single-column inspector's width and
// visible stream rows so scrolling clamps to what the compact frame shows.
func (m *dashModel) compactInspectorViewport(index int) (int, int) {
	width := m.frameWidth()
	if m.view == viewFocus {
		height := m.compactFocusInspectorHeight()
		visible := max(height-1-len(m.inspectorHeaderLines(index, width, true)), 0)
		return width, visible
	}
	budget := m.compactLayout(width).drawerRows
	body := max(budget-2, 0)
	limit := body - body/2
	visible := max(limit-len(m.inspectorHeaderLines(index, width, false)), 0)
	return width, visible
}

// maxInspectorScroll is the newest offset that still fills the pane.
func (m *dashModel) maxInspectorScroll(index int) int {
	if index < 0 || index >= len(m.agents) {
		return 0
	}
	width, visible := m.inspectorViewport(index)
	stream := m.inspectorStream(index, width)
	return max(len(stream)-visible, 0)
}

// scrollInspector moves the focused stream. Positive delta reads older lines.
func (m *dashModel) scrollInspector(delta int) {
	index := m.focusIndex()
	if index < 0 {
		return
	}
	buffer := m.inspector(index)
	buffer.scrollOffset = min(max(buffer.scrollOffset+delta, 0), m.maxInspectorScroll(index))
}

// inspectorStream renders tool calls, errors, and thought prose in
// chronological arrival order.
func (m *dashModel) inspectorStream(index, width int) []string {
	buffer, ok := m.inspectors[index]
	if !ok || buffer == nil {
		return nil
	}
	lines := make([]string, 0, len(buffer.entries))
	for _, entry := range buffer.entries {
		ts := entry.at.Format("15:04:05")
		switch entry.kind {
		case entryTool:
			badge := toolBadge(entry.verb)
			prefix := subtleStyle.Render(ts+" ") + badge
			arg := stripWorktreeRoot(entry.arg, m.worktree)
			if arg == "" {
				lines = append(lines, fit(prefix, width))
				continue
			}
			prefixWidth := lipgloss.Width(ts) + 1 + lipgloss.Width(badge) + 1
			if width > prefixWidth+4 {
				wrapped := wrapInline(arg, width-prefixWidth)
				if len(wrapped) == 0 {
					lines = append(lines, fit(prefix, width))
					continue
				}
				lines = append(lines, prefix+" "+wrapped[0])
				indent := strings.Repeat(" ", prefixWidth)
				for _, cont := range wrapped[1:] {
					lines = append(lines, indent+cont)
				}
			} else {
				lines = append(lines, fit(ts+" "+entry.verb+" "+arg, width))
			}
		case entryError:
			text := ts + " ! " + stripWorktreeRoot(entry.text, m.worktree)
			for _, wrapped := range wrapInline(text, width) {
				lines = append(lines, failStyle.Render(wrapped))
			}
		case entryThought:
			for paragraph := range strings.SplitSeq(entry.text, "\n") {
				wrapped := wrapInline(paragraph, max(width-2, 1))
				for i, line := range wrapped {
					if i == 0 {
						lines = append(lines, italicStyle.Render("› "+line))
					} else {
						lines = append(lines, italicStyle.Render("  "+line))
					}
				}
			}
		}
	}
	return lines
}

// activityDivider frames the log with a label and a scroll position.
func activityDivider(label, right string, width int) string {
	left := "── " + label + " "
	fill := width - lipgloss.Width(left) - 2
	if right != "" {
		fill = width - lipgloss.Width(left) - lipgloss.Width(right) - 4
	}
	if fill < 2 {
		return subtleStyle.Render(fit(left+right, width))
	}
	line := left + strings.Repeat("─", fill)
	if right != "" {
		line += " " + right + " ──"
	} else {
		line += "──"
	}
	return subtleStyle.Render(fit(line, width))
}

// renderFooter draws the keys, a live hold, and the stop reason. Keys use the
// shared plain hint line rather than boxed pills.
func (m *dashModel) renderFooter(width int) string {
	var b strings.Builder
	switch {
	case m.stopped:
		b.WriteString(failStyle.Render("stopped  "))
		b.WriteString(warnStyle.Render(fit(m.stopReason, width-12)))
		b.WriteByte('\n')
		for _, line := range m.recoveryLines(width) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	case m.runView != nil && m.runView.Held(m.now()):
		heading := m.runView.HoldHeading(m.now())
		b.WriteString(warnStyle.Render("holding  "))
		b.WriteString(warnStyle.Render(fit(heading, width-11)))
		b.WriteByte('\n')
		for _, line := range m.holdLines(width) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	case m.runView != nil && m.runView.HoldExpired(m.now()):
		b.WriteString(failStyle.Render("stopped  "))
		b.WriteString(warnStyle.Render(fit("hold deadline passed", width-12)))
		b.WriteByte('\n')
		for _, line := range m.recoveryLines(width) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	case m.finished:
		b.WriteString(okStyle.Render("run complete"))
		b.WriteByte('\n')
	}
	if m.holding {
		b.WriteString(okStyle.Render("press any key to close"))
	} else {
		hints := make([]KeyHelp, 0, 7)
		hints = append(hints, KeyHelp{Key: "ctrl+c", Action: "quit"})
		if m.opts.HostedAgents {
			// Herdr's native panes own attach, pinning, focus, and scrolling.
			if m.hasStats() {
				hints = append(hints, m.statsHint())
			}
			if !m.compactViewport() || m.logPane {
				hints = append(hints, m.logHint())
			}
		} else {
			if m.opts.OpenSession != nil {
				hints = append(hints, KeyHelp{Key: "a", Action: "attach"})
			}
			hints = append(hints, KeyHelp{Key: "1-9", Action: "pin"})
			if m.view == viewFocus {
				hints = append(hints,
					KeyHelp{Key: "esc", Action: "overview"},
					KeyHelp{Key: "j/k", Action: "scroll"},
					KeyHelp{Key: "f", Action: "follow"},
				)
			} else {
				hints = append(hints, KeyHelp{Key: "v", Action: "focus"})
				if m.hasStats() {
					hints = append(hints, m.statsHint())
				}
				if !m.compactViewport() || m.logPane {
					hints = append(hints, m.logHint())
				}
				if !m.opts.PickPhases && len(m.opts.Roster) == 0 {
					hints = append(hints,
						KeyHelp{Key: "j/k", Action: "scroll"},
						KeyHelp{Key: "f", Action: "follow"},
					)
				}
			}
		}
		keysLine := renderFooterHints(hints, width)
		rosterNote := ""
		switch {
		case m.opts.PickPhases:
			rosterNote = "agents are editable at each phase boundary"
		case len(m.opts.Roster) > 0:
			rosterNote = "agents follow the saved phase roster"
		}
		if rosterNote != "" {
			note := hintStyle.Render(rosterNote)
			if lipgloss.Width(keysLine)+2+lipgloss.Width(note) <= width {
				b.WriteString(planLine(keysLine, note, width))
			} else {
				b.WriteString(fit(keysLine+hintStyle.Render("  ·  "+rosterNote), width))
			}
		} else {
			b.WriteString(keysLine)
		}
	}
	b.WriteByte('\n')
	lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
	for i, line := range lines {
		lines[i] = fit(line, width)
	}
	return strings.Join(lines, "\n") + "\n"
}

// logHint names the Event Log toggle for the footer: the key opens the log when
// status is showing and returns to status when the log is up.
func (m *dashModel) logHint() KeyHelp {
	if m.logPane {
		return KeyHelp{Key: "l", Action: "status"}
	}
	return KeyHelp{Key: "l", Action: "log"}
}

// statsHint names the Cost & Stats toggle for the footer.
func (m *dashModel) statsHint() KeyHelp {
	if m.statsPane {
		return KeyHelp{Key: "s", Action: "status"}
	}
	return KeyHelp{Key: "s", Action: "stats"}
}

// recoveryLines draws the blocked role, question, remedy, and resume command
// beside a stopped run. It falls back to the loaded run view when the live
// event carried no blocker, and to nothing for an older run.
func (m *dashModel) recoveryLines(width int) []string {
	blocker := m.blocker
	if blocker == nil && m.runView != nil {
		blocker = m.runView.Blocker
	}
	if blocker == nil {
		if m.runView != nil && m.runView.HoldExpired(m.now()) {
			lines := appendRecoveryField(nil, "blocked", "hold deadline passed", width, failStyle)
			if m.change != "" && m.runID != "" {
				resume := fmt.Sprintf("good-vibes implement %s --run %s", m.change, m.runID)
				lines = appendRecoveryField(lines, "resume", resume, width, subtleStyle)
			}
			return lines
		}
		return nil
	}
	description := blocker.Summary() + " needs you"
	if blocker.Phase > 0 {
		description += fmt.Sprintf(" · phase %d", blocker.Phase)
	}
	if blocker.Task > 0 {
		description += fmt.Sprintf(" task %d", blocker.Task)
	}
	lines := appendRecoveryField(nil, "blocked", description, width, failStyle)
	lines = appendRecoveryField(lines, "question", blocker.Question, width, warnStyle)
	lines = appendRecoveryField(lines, "remedy", blocker.Remedy, width, warnStyle)
	lines = appendRecoveryField(lines, "next", blocker.Next(), width, warnStyle)
	if m.change != "" && m.runID != "" {
		resume := fmt.Sprintf("good-vibes implement %s --run %s", m.change, m.runID)
		lines = appendRecoveryField(lines, "resume", resume, width, subtleStyle)
	}
	return lines
}

// holdLines draws the question, remedy, and next step for a live hold. The
// heading is drawn by the footer, and a hold offers no resume because the run
// continues by itself.
func (m *dashModel) holdLines(width int) []string {
	if m.runView == nil {
		return nil
	}
	now := m.now()
	var lines []string
	if blocker := m.runView.Blocker; blocker != nil {
		lines = appendRecoveryField(lines, "question", blocker.Question, width, warnStyle)
		lines = appendRecoveryField(lines, "remedy", blocker.Remedy, width, warnStyle)
	}
	lines = appendRecoveryField(lines, "next", m.runView.HoldAction(now), width, warnStyle)
	return lines
}

// appendRecoveryField wraps one labeled value, indenting continuation lines
// under the value so a long question stays readable.
func appendRecoveryField(
	lines []string,
	label, text string,
	width int,
	style lipgloss.Style,
) []string {
	if text == "" {
		return lines
	}
	const labelWidth = 8
	prefix := labelStyle.Width(labelWidth).Render(label) + " "
	indent := strings.Repeat(" ", labelWidth+1)
	room := max(width-labelWidth-1, 1)
	wrapped := wrapInline(text, room)
	if len(wrapped) == 0 {
		return append(lines, fit(prefix, width))
	}
	lines = append(lines, prefix+style.Render(wrapped[0]))
	for _, cont := range wrapped[1:] {
		lines = append(lines, indent+style.Render(cont))
	}
	return lines
}

// spinnerFrame returns one frame of the braille spinner.
func spinnerFrame(frame int) string {
	frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return frames[frame%len(frames)]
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
