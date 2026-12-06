package tui

import (
	"fmt"
	"image/color"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// Terminal sizes below these thresholds cannot hold the split layouts without
// clipping, so the dashboard degrades to a single column.
const (
	compactViewportWidth  = 80
	compactViewportHeight = 20
)

// render draws the dashboard frame.
func (m *dashModel) render() string {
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
	left := m.renderMasterPane(leftWidth, height, nil)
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
// Herdr's native panes. The wide layout stacks the full-width plan, lanes,
// roster, verification detail, and Event Log or Usage. Compact terminals reduce
// the same sections to one column. Neither layout draws a Live Inspector or a
// Focus Mode minimap.
func (m *dashModel) renderHosted(width int) string {
	if m.compactViewport() {
		return m.renderCompact(width)
	}
	header := m.renderHeader(width)
	footer := m.renderFooter(width)
	height := m.overviewBodyHeightWith(header, footer)
	body := m.renderMasterPane(width, height, m.verifyGateBlock(width))

	var b strings.Builder
	b.WriteString(header)
	b.WriteByte('\n')
	b.WriteString(body)
	b.WriteByte('\n')
	b.WriteString(footer)
	return b.String()
}

// masterDetailWidths splits Overview Mode into ~55% left (Plan, Roster, Event
// Log/Usage) and ~45% right (full-height Live Inspector), reserving 3 columns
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

// renderMasterPane draws Plan, active Lanes, the Roster & Gates grid, optional
// verification detail, and Event Log (or Usage), with explicit row budgets so
// Roster & Gates and Event Log/Usage never clip off short terminals. The
// headless layouts pass nil verify; the hosted dashboard passes its inline
// verification block so it sits between the roster and the bottom drawer.
func (m *dashModel) renderMasterPane(width, height int, verify []string) string {
	if height <= 0 {
		return ""
	}
	plan := m.renderPlan(width)
	lanes := m.renderLanes(width)
	agents := m.renderAgents(width)

	planLines := lineCount(plan)
	lanesLines := lineCount(lanes)
	agentsLines := lineCount(agents)

	minBottom := min(3, height)
	var usageText string
	if m.usagePane {
		usageText = strings.TrimRight(m.renderUsage(width), "\n")
		usageNeed := lineCount(usageText)
		minBottom = min(max(minBottom, usageNeed), max(height/2, 4))
		minBottom = min(minBottom, height)
	}

	// Verification detail is reserved before the plan and lanes shrink, so an
	// active gate keeps its check names and failure tails visible.
	verifyBudget := min(len(verify), max(height-minBottom-1, 0))

	availForAgents := max(height-minBottom-verifyBudget-min(planLines, 5)-min(lanesLines, 2), 0)
	if agentsLines > availForAgents && len(m.agents) > 0 {
		agents = m.renderCompactAgents(width, max(availForAgents, 1))
		agentsLines = lineCount(agents)
	}

	remaining := max(height-agentsLines-verifyBudget-minBottom, 0)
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

	var verifyBlock string
	if verifyBudget > 0 {
		verifyBlock = strings.Join(verify[:verifyBudget], "\n")
	}

	var sections []string
	if plan != "" {
		sections = append(sections, plan)
	}
	if lanes != "" {
		sections = append(sections, lanes)
	}
	if agents != "" {
		sections = append(sections, agents)
	}
	if verifyBlock != "" {
		sections = append(sections, verifyBlock)
	}

	gaps := len(sections)
	useBlankLines := gaps > 0 && remaining >= gaps+3
	if useBlankLines {
		remaining -= gaps
	}

	bottomBudget := minBottom + remaining
	var bottom string
	if m.usagePane {
		bottom = trimBlockLines(usageText, bottomBudget)
	} else {
		bottom = strings.TrimRight(m.renderActivityLimit(width, max(bottomBudget-1, 0)), "\n")
	}
	if bottom != "" {
		sections = append(sections, bottom)
	}

	sep := "\n"
	if useBlankLines {
		sep = "\n\n"
	}
	return strings.Join(sections, sep)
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
// too small for the card row and the split drawer. Every section keeps its own
// row budget, so a short terminal drops sections instead of clipping them.
func (m *dashModel) renderCompact(width int) string {
	header := m.renderHeader(width)
	footer := strings.TrimRight(m.renderFooter(width), "\n")
	remaining := -1
	if m.height > 0 {
		remaining = max(m.height-lineCount(header)-lineCount(footer), 1)
	}

	blocks := []string{header}
	if remaining < 0 || remaining > 2 {
		if plan := m.renderCompactPlan(width); plan != "" {
			blocks = append(blocks, plan)
			if remaining > 0 {
				remaining--
			}
		}
	}
	if lanes := m.renderLanes(width); lanes != "" {
		blocks = append(blocks, lanes)
		if remaining > 0 {
			remaining -= lineCount(lanes)
		}
	}

	agentLimit := -1
	if remaining >= 0 {
		agentLimit = max(remaining-2, 0)
	}
	if agents := m.renderCompactAgents(width, agentLimit); agents != "" {
		blocks = append(blocks, agents)
	}

	drawerBudget := m.compactDrawerRows(width)
	if drawer := m.renderCompactDrawer(width, drawerBudget); drawer != "" {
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

// renderCompactAgents lists one line per agent and the gate summary. A limit of
// zero hides the list; a negative limit keeps every row.
func (m *dashModel) renderCompactAgents(width, limit int) string {
	if limit == 0 || len(m.agents) == 0 {
		return ""
	}
	lines := make([]string, 0, len(m.agents)+1)
	focused := m.focusIndex()
	for _, agent := range m.agents {
		label := fmt.Sprintf("[%d] %s", agent.index+1, agentLabel(agent))
		if agent.index == focused {
			label += " " + labelStyle.Render("★")
		}
		if m.opts.HostedAgents {
			label = agentLabel(agent)
		}
		lines = append(lines, planLine(label, m.agentStatus(agent), width))
	}
	status, _, _ := m.gateState(m.gateSummary())
	lines = append(lines, planLine("[Σ] Gate Consensus", status, width))
	if limit > 0 && len(lines) > limit {
		hidden := len(lines) - limit + 1
		lines = append(lines[:limit-1], subtleStyle.Render(fmt.Sprintf("  +%d more", hidden)))
	}
	return strings.Join(lines, "\n")
}

// renderCompactDrawer stacks Global Activity above the Live Inspector instead
// of putting them side by side.
func (m *dashModel) renderCompactDrawer(width, budget int) string {
	if budget < 2 {
		return ""
	}
	if m.opts.HostedAgents {
		return m.renderHostedCompactDrawer(width, budget)
	}
	body := budget - 2
	activityLimit := body / 2
	inspectorLimit := body - activityLimit
	var b strings.Builder
	b.WriteString(m.renderActivityLimit(width, activityLimit))
	b.WriteString(m.renderInspectorLimit(width, inspectorLimit))
	return strings.TrimRight(b.String(), "\n")
}

// renderHostedCompactDrawer stacks verification detail above an activity-only
// drawer. Native agent panes replace the Live Inspector.
func (m *dashModel) renderHostedCompactDrawer(width, budget int) string {
	verify := m.verifyGateBlock(width)
	verifyBudget := min(len(verify), max(budget-1, 0))
	activityBudget := max(budget-verifyBudget, 1)
	var b strings.Builder
	for _, line := range verify[:verifyBudget] {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	b.WriteString(m.renderActivityLimit(width, max(activityBudget-1, 0)))
	return strings.TrimRight(b.String(), "\n")
}

// compactDrawerBudget bounds the stacked drawer so the compact frame stays
// short.
func (m *dashModel) compactDrawerBudget() int {
	if m.height <= 0 {
		return 6
	}
	return min(max(m.height/3, 2), 8)
}

// compactDrawerRows is the drawer budget left after the header, plan, agent
// rows, and footer. Scrolling uses the same number so its clamp matches what
// the compact frame draws.
func (m *dashModel) compactDrawerRows(width int) int {
	budget := m.compactDrawerBudget()
	if m.height <= 0 {
		return budget
	}
	remaining := max(m.height-lineCount(m.renderHeader(width))-lineCount(m.renderFooter(width)), 1)
	if remaining > 2 {
		if plan := m.renderCompactPlan(width); plan != "" {
			remaining--
		}
	}
	if lanes := m.renderLanes(width); lanes != "" {
		remaining -= lineCount(lanes)
	}
	if agentLimit := max(remaining-2, 0); agentLimit != 0 {
		if agents := m.renderCompactAgents(width, agentLimit); agents != "" {
			remaining -= lineCount(agents)
		}
	}
	return min(budget, remaining)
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
	left := titleStyle.Render("good-vibes implement") + " · " + valueStyle.Render(m.change)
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

// renderUsage replaces Event Log with the run's token, model, time, and role
// breakdown. Every table comes from the loaded run view, so the pane agrees
// with status and the panel. The Time block uses the same rollup function as
// summary.md and appears only when a harness recorded a ledger field.
func (m *dashModel) renderUsage(width int) string {
	var b strings.Builder
	b.WriteString(activityDivider("Usage", "u activity", width))
	b.WriteByte('\n')
	if m.runView == nil {
		b.WriteString(subtleStyle.Render(fit("  no usage yet", width)))
		b.WriteByte('\n')
		return b.String()
	}
	usage := m.runView.Usage
	if usage.Empty() {
		b.WriteString(subtleStyle.Render(fit("  no usage yet", width)))
		b.WriteByte('\n')
		return b.String()
	}
	for _, line := range usageKindLines(usage, width) {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if models := usage.ModelsByCost(); len(models) > 0 {
		b.WriteString(subtleStyle.Render(fit("Models", width)))
		b.WriteByte('\n')
		for _, model := range models {
			cost := "$—"
			if model.Usage.HasCost {
				cost = formatPlanCost(model.Usage.CostUSD)
			}
			tokens := formatTokens(model.Usage.TotalTokens())
			right := subtleStyle.Render(tokens + "  " + cost)
			b.WriteString(planLine("  "+model.Model, right, width))
			b.WriteByte('\n')
		}
	}
	if usage.HasLedger() {
		var commands []orchestrate.CommandStat
		var checks []orchestrate.CheckTally
		if m.runView.Run != nil {
			commands = m.runView.Run.Commands
			checks = m.runView.Run.GateChecks
		}
		ledger := orchestrate.BuildTimeLedger(usage, commands, checks)
		if len(ledger.Buckets) > 0 {
			b.WriteString(subtleStyle.Render(fit("Time", width)))
			b.WriteByte('\n')
			for _, bucket := range ledger.Buckets {
				right := subtleStyle.Render(
					formatPlanDuration(time.Duration(bucket.DurationMS)*time.Millisecond) +
						fmt.Sprintf("  %.0f%%  ", bucket.Share*100) +
						timeShareBar(bucket.Share),
				)
				b.WriteString(planLine("  "+bucket.Label, right, width))
				b.WriteByte('\n')
			}
		}
	}
	shares := usage.RoleShares()
	if len(shares) > 0 {
		b.WriteString(subtleStyle.Render(fit("Roles", width)))
		b.WriteByte('\n')
		names := make([]string, 0, len(shares))
		for name := range shares {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			role := usage.Roles[name]
			duration := time.Duration(role.DurationMS) * time.Millisecond
			cost := "$—"
			share := "—"
			if role.HasCost {
				cost = formatPlanCost(role.CostUSD)
				share = fmt.Sprintf("%.0f%%", shares[name].Cost*100)
			}
			right := subtleStyle.Render(formatPlanDuration(duration) + "  " + cost + "  " + share)
			b.WriteString(planLine("  "+name, right, width))
			b.WriteByte('\n')
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// timeBarCells is how many cells the Usage view's time bar spans.
const timeBarCells = 10

// timeShareBar renders a bucket's share as a ten-cell bar. A share over one
// fills the bar, so a rounded bucket never draws past its column.
func timeShareBar(share float64) string {
	filled := int(max(share, 0)*timeBarCells + 0.5)
	filled = min(max(filled, 0), timeBarCells)
	return strings.Repeat("█", filled) + strings.Repeat("░", timeBarCells-filled)
}

// usageKindLines names the four token kinds and the cache hit rate. The second
// line keeps the row readable in the half-width drawer.
func usageKindLines(usage orchestrate.Usage, width int) []string {
	hit := ""
	if rate, ok := usage.CacheHitRate(); ok {
		hit = fmt.Sprintf(" (%.0f%%)", rate*100)
	}
	first := fmt.Sprintf("new %s · cached %s%s",
		formatTokens(usage.FreshInput()), formatTokens(usage.CacheReadTokens), hit)
	second := fmt.Sprintf("cache write %s · out %s",
		formatTokens(usage.CacheWriteTokens), formatTokens(usage.OutputTokens))
	return []string{fit(first, width), fit(second, width)}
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

// renderHeader draws one HUD line with the run's totals on the right.
func (m *dashModel) renderHeader(width int) string {
	left := titleStyle.Render("good-vibes implement") + " · " + valueStyle.Render(m.change)
	if badges := ratingBadges(m.changeRatings()); badges != "" {
		left += "  " + badges
	}
	if m.profile != "" {
		left += subtleStyle.Render(" · " + m.profile)
	}
	right := subtleStyle.Render(m.runStats())
	line := planLine(left, right, width)
	if m.runView == nil {
		if position := m.positionLine(); position != "" {
			line += "\n" + subtleStyle.Render(fit(position, width))
		}
	}
	return line + "\n" + subtleStyle.Render(strings.Repeat("─", width))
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

// runStats is the global tasks, spend, and time cluster.
func (m *dashModel) runStats() string {
	parts := make([]string, 0, 3)
	if m.runView != nil {
		if m.runView.TasksTotal > 0 {
			parts = append(parts, fmt.Sprintf("Tasks: %d/%d", m.runView.TasksDone, m.runView.TasksTotal))
		}
		if m.runView.Usage.HasCost {
			parts = append(parts, "Cost: "+formatPlanCost(m.runView.Usage.CostUSD))
		} else {
			parts = append(parts, "Cost: $—")
		}
	}
	elapsed := m.now().Sub(m.started).Round(time.Second)
	if !m.finished {
		parts = append(parts, "⏱ "+formatPlanDuration(elapsed))
	}
	return strings.Join(parts, "  │  ")
}

// renderPlan draws the phases around the run's position. Finished phases fold
// to one line, the current phase opens into its tasks, and future phases stay
// one line each.
func (m *dashModel) renderPlan(width int) string {
	if m.runView == nil || len(m.runView.Phases) == 0 {
		return ""
	}
	phases := m.runView.Phases
	current := m.currentPhaseIndex()
	start, end := windowRange(len(phases), current, m.planPhaseLimit())
	var b strings.Builder
	if start > 0 {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("  ↑ %d earlier phases", start)))
		b.WriteByte('\n')
	}
	for i := start; i < end; i++ {
		b.WriteString(m.renderPhaseLine(phases[i], i == current, width))
		b.WriteByte('\n')
		if i == current {
			b.WriteString(m.renderPhaseTasks(phases[i], width))
		}
	}
	if end < len(phases) {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("  ↓ %d later phases", len(phases)-end)))
		b.WriteByte('\n')
	}
	if m.runView.Final != nil {
		b.WriteString(m.renderFinalGate(width))
	}
	return strings.TrimRight(b.String(), "\n")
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
		parts = append(parts, reviewer.String())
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

	suffix := "  " + stageLabel
	if len(parts) > 0 {
		suffix += "  " + strings.Join(parts, " · ")
	}

	if gate.Stage == orchestrate.GateStageApproved {
		left := okStyle.Render("✓") + doneTextStyle.Render(" Final gate"+suffix)
		right := planTrailingCluster("", taskStatusCell(okStyle.Render("✓")+doneTextStyle.Render(" approved")))
		return planLine(left, right, width)
	}
	if !active {
		left := "▸ Final gate" + suffix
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
	statusStyle := labelStyle
	if gate.Stage == orchestrate.GateStageVerify || gate.Stage == orchestrate.GateStageFix {
		statusStyle = warnStyle
	}
	statusCell := taskStatusCell(statusStyle.Render(status))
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

// planPhaseLimit keeps the plan from crowding out the rest of the frame.
func (m *dashModel) planPhaseLimit() int {
	if m.height <= 0 {
		return 6
	}
	return min(max(m.height/6, 3), 8)
}

// planTaskLimit keeps a long phase readable.
func (m *dashModel) planTaskLimit() int {
	if m.height <= 0 {
		return 8
	}
	return min(max(m.height/5, 4), 12)
}

// renderPhaseLine draws one phase and its totals.
func (m *dashModel) renderPhaseLine(phase runview.Phase, current bool, width int) string {
	count := "(" + taskCount(phase.TasksTotal) + ")"
	switch {
	case current:
		count = fmt.Sprintf("(%d/%d tasks)", phase.TasksDone, phase.TasksTotal)
	case phase.State == runview.PhaseDone:
		count = "(" + taskCount(phase.TasksTotal) + " complete)"
	case phase.TasksDone > 0:
		count = fmt.Sprintf("(%d/%d tasks)", phase.TasksDone, phase.TasksTotal)
	}
	title := PhaseLabel(phase.Number, phase.Name)
	badges := ratingBadges(phaseRatings(phase))
	countText := "  " + count
	right := m.phaseCluster(phase, current)
	switch {
	case current:
		left := activeTextStyle.Render(title + countText)
		if badges != "" {
			left = activeTextStyle.Render(title) + "  " + badges + activeTextStyle.Render(countText)
		}
		return planLine(labelStyle.Render("▸ ")+left, subtleStyle.Render(right), width)
	case phase.State == runview.PhaseDone:
		left := doneTextStyle.Render(title + countText)
		if badges != "" {
			left = doneTextStyle.Render(title) + "  " + badges + doneTextStyle.Render(countText)
		}
		return planLine(okStyle.Render("✓ ")+left, doneTextStyle.Render(right), width)
	default:
		if badgeText := phaseRatings(phase).Badges(); badgeText != "" {
			title += "  " + badgeText
		}
		title += countText
		return subtleStyle.Render(planLine("  "+title, right, width))
	}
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

// renderPhaseTasks draws the current phase's tasks with a window around the
// running task.
func (m *dashModel) renderPhaseTasks(phase runview.Phase, width int) string {
	cursor := -1
	if phase.Number == m.phase {
		cursor = m.task - 1
	}
	start, end := windowRange(len(phase.Tasks), cursor, m.planTaskLimit())
	var b strings.Builder
	if start > 0 {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("    … %d earlier tasks", start)))
		b.WriteByte('\n')
	}
	for i := start; i < end; i++ {
		b.WriteString(m.renderTaskLine(phase, i+1, phase.Tasks[i], width))
		b.WriteByte('\n')
	}
	if end < len(phase.Tasks) {
		b.WriteString(subtleStyle.Render(fmt.Sprintf(
			"    … %d more tasks", len(phase.Tasks)-end,
		)))
		b.WriteByte('\n')
	}
	return b.String()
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
	return fmt.Sprintf("%*s │ %*s", planCostWidth, costText, planDurWidth, durText)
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

// renderTaskLine draws one task, its status, and its totals. Completed and
// queued tasks collapse to one truncated inline-styled line; only the active
// task wraps and shows the live pipeline below.
func (m *dashModel) renderTaskLine(
	phase runview.Phase,
	index int,
	task runview.Task,
	width int,
) string {
	current := phase.Number == m.phase && index == m.task
	done := task.Done
	var statusCell string
	if done {
		statusCell = taskStatusCell(okStyle.Render("✓") + doneTextStyle.Render(" complete"))
	} else {
		status, statusStyle := m.taskStatus(done, current)
		statusCell = taskStatusCell(statusStyle.Render(status))
	}

	right := ""
	if done || current {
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
			if done {
				right = doneTextStyle.Render(costDur)
			} else {
				right = subtleStyle.Render(costDur)
			}
		}
	}
	rightCluster := planTrailingCluster(right, statusCell)

	prefix := fmt.Sprintf("    %d. ", index)
	room := width - lipgloss.Width(prefix) - lipgloss.Width(rightCluster) - 2
	if !current || done {
		textStyle := subtleStyle
		if done {
			textStyle = doneTextStyle
		}
		text := fitInlineStyled(task.Text, max(room, 12), textStyle)
		return planLine(textStyle.Render(prefix)+text, rightCluster, width)
	}
	wrapped := wrapInlineStyled(task.Text, max(room, 12), activeTextStyle)
	if len(wrapped) == 0 {
		wrapped = []string{""}
	}
	indent := strings.Repeat(" ", lipgloss.Width(prefix))
	lines := make([]string, 0, len(wrapped)+1)
	lines = append(lines, planLine(activeTextStyle.Render(prefix)+wrapped[0], rightCluster, width))
	for _, line := range wrapped[1:] {
		lines = append(lines, fit(indent+line, width))
	}
	lines = append(lines, m.pipelineLine(indent, width))
	return strings.Join(lines, "\n")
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

// renderAgents draws one card per worker and reviewer, followed by the Verify
// Gate and Gate Consensus cards in a responsive multi-column grid sized to
// width.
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
	cardCount := len(agents)
	if extra > 0 {
		cardCount++
	}
	// Include [V] Verify Gate and [Σ] Gate Consensus in the grid.
	totalCards := cardCount + 2
	cols := rosterCardsPerRow(width, totalCards)
	gap := 0
	if cols > 1 {
		gap = 1
	}
	cardWidth := (width - gap*(cols-1)) / max(cols, 1)
	cardWidth = min(cardWidth, 44)
	if cardWidth < 18 && width >= 18 && cols == 1 {
		cardWidth = width
	}

	cards := make([]string, 0, totalCards)
	for _, agent := range agents {
		cards = append(cards, m.renderCard(agent, cardWidth))
	}
	if extra > 0 {
		cards = append(cards, m.renderMoreCard(extra, cardWidth))
	}
	cards = append(cards, m.renderVerifyCard(cardWidth), m.renderGateCard(cardWidth))

	rows := make([]string, 0, (len(cards)+cols-1)/cols)
	for i := 0; i < len(cards); i += cols {
		end := min(i+cols, len(cards))
		rowCards := cards[i:end]
		if gap == 0 || len(rowCards) == 1 {
			rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, rowCards...))
			continue
		}
		spaced := make([]string, 0, len(rowCards)*2-1)
		for j, card := range rowCards {
			if j > 0 {
				spaced = append(spaced, " ")
			}
			spaced = append(spaced, card)
		}
		rows = append(rows, lipgloss.JoinHorizontal(lipgloss.Top, spaced...))
	}
	return strings.Join(rows, "\n")
}

// rosterCardsPerRow chooses the column count for the Roster & Gates grid:
// 1 column below 48 cols, 2 columns for 48..95 (and 4-card layouts below 116 so
// card titles and usage lines fit without truncation), and up to 4 columns at
// 116+ cols.
func rosterCardsPerRow(width, count int) int {
	if count <= 1 || width < 48 {
		return 1
	}
	if width <= 95 {
		return min(2, count)
	}
	if width < 116 {
		if count == 3 {
			return 3
		}
		return min(2, count)
	}
	return min(4, count)
}

// cardBodyHeight keeps every card in the row the same height.
const cardBodyHeight = 4

// renderCard draws one agent. The name and selection hotkey sit in the top
// border so the body stays free for live state.
func (m *dashModel) renderCard(agent agentCard, width int) string {
	style := idleStyle
	borderColor := colorLine
	if agent.state == orchestrate.AgentWorking {
		style = focusStyle
		borderColor = colorCyan
	}
	name := RoleLabel(agent.role)
	if len(m.agents) > 1 {
		if agent.index == 0 {
			name = "worker · " + name
		} else {
			name = fmt.Sprintf("reviewer %d · %s", agent.index, name)
		}
	}
	title := fmt.Sprintf("[%d] %s", agent.index+1, name)
	if agent.index == m.focusIndex() {
		title += " ★"
	}
	if m.opts.HostedAgents {
		// Native panes own selection, so a hotkey or pin star would mislead.
		title = name
	}
	rendered := style.Width(width).Height(cardBodyHeight).Render(m.cardBody(agent, width))
	lines := strings.Split(rendered, "\n")
	if len(lines) > 0 {
		top := cardTop(title, width)
		lines[0] = lipgloss.NewStyle().Foreground(borderColor).Render(top)
	}
	return strings.Join(lines, "\n")
}

// renderMoreCard stands in for agents hidden by the card limit.
func (m *dashModel) renderMoreCard(extra, width int) string {
	rendered := idleStyle.Width(width).Height(cardBodyHeight).Render(
		subtleStyle.Render(fmt.Sprintf("+%d more", extra)),
	)
	lines := strings.Split(rendered, "\n")
	if len(lines) > 0 {
		top := cardTop(fmt.Sprintf("[+%d]", extra), width)
		lines[0] = lipgloss.NewStyle().Foreground(colorLine).Render(top)
	}
	return strings.Join(lines, "\n")
}

// gateSummary is reviewer convergence for the Gate Consensus card.
type gateSummary struct {
	reviewers int
	approved  int
	failed    int
	working   int
	issues    int
}

// gateSummary folds every reviewer card into one convergence breakdown.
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

// gateState names the consensus state, picks its style, and chooses the card's
// border color so the border and label never drift apart.
func (m *dashModel) gateState(summary gateSummary) (string, lipgloss.Style, color.Color) {
	switch {
	case m.stopped:
		return "✗ stopped", failStyle, colorRed
	case summary.reviewers == 0:
		if m.stage >= stageReview {
			return "✓ no reviewers", okStyle, colorGreen
		}
		return "○ waiting", subtleStyle, colorLine
	case summary.failed > 0 || m.changesRequested:
		return "↺ changes requested", warnStyle, colorYellow
	case summary.approved == summary.reviewers:
		return fmt.Sprintf("✓ %d/%d approved", summary.approved, summary.reviewers), okStyle, colorGreen
	case summary.approved+summary.failed > 0 || summary.working > 0 || m.stage >= stageReview:
		reviewed := summary.approved + summary.failed
		return fmt.Sprintf("⏳ %d/%d Reviewing", reviewed, summary.reviewers), selectedStyle, colorCyan
	default:
		return "○ waiting", subtleStyle, colorLine
	}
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

// renderVerifyCard draws the [V] Verify Gate card with live check status,
// failure budget, and up to three check rows from activeChecks().
func (m *dashModel) renderVerifyCard(width int) string {
	checks := m.activeChecks()
	status, statusStyle, borderColor := m.verifyCardState(checks)

	room := max(width-4, 1)
	lines := make([]string, 0, cardBodyHeight)

	line1 := statusStyle.Render(status)
	if m.verifyFails > 0 {
		budget := fmt.Sprintf("fails %d", m.verifyFails)
		if m.maxVerifyFails > 0 {
			budget = fmt.Sprintf("fails %d/%d", m.verifyFails, m.maxVerifyFails)
		}
		line1 += "  " + warnStyle.Render(budget)
	}
	lines = append(lines, fit(line1, room))

	if len(checks) == 0 {
		lines = append(lines, subtleStyle.Render(fit("no checks yet", room)))
	} else {
		now := m.now()
		limit := min(len(checks), 3)
		if len(checks) > 3 {
			limit = 2
		}
		for _, check := range checks[:limit] {
			lines = append(lines, renderVerifyCardCheckRow(check, now, m.frame, room))
		}
		if len(checks) > 3 {
			lines = append(lines, subtleStyle.Render(fit(fmt.Sprintf("+%d more", len(checks)-2), room)))
		}
	}
	for len(lines) < cardBodyHeight {
		lines = append(lines, "")
	}

	rendered := idleStyle.BorderForeground(borderColor).Width(width).Height(cardBodyHeight).Render(
		strings.Join(lines[:cardBodyHeight], "\n"),
	)
	renderedLines := strings.Split(rendered, "\n")
	if len(renderedLines) > 0 {
		top := cardTop("[V] Verify Gate", width)
		renderedLines[0] = lipgloss.NewStyle().Foreground(borderColor).Render(top)
	}
	return strings.Join(renderedLines, "\n")
}

// verifyCardState maps verify stage and activeChecks() to the card's status
// label, style, and border color.
func (m *dashModel) verifyCardState(checks []orchestrate.CheckState) (string, lipgloss.Style, color.Color) {
	if m.stopped {
		return "✗ stopped", failStyle, colorRed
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
		return "✗ failed", failStyle, colorRed
	case running > 0 || m.verify == "running" || m.stage == stageVerify:
		return spinnerFrame(m.frame) + " running", warnStyle, colorYellow
	case m.verify == "passed" || m.stage > stageVerify || (total > 0 && passed == total):
		return "✓ passed", okStyle, colorGreen
	default:
		return "○ waiting", subtleStyle, colorLine
	}
}

func renderVerifyCardCheckRow(check orchestrate.CheckState, now time.Time, frame, width int) string {
	glyph, style := verifyCheckGlyph(check.State)
	if check.State == orchestrate.CheckRunning {
		glyph = spinnerFrame(frame)
		style = warnStyle
	} else if check.State == orchestrate.CheckPassed && check.Reused {
		glyph = "↺"
	}
	line := style.Render(glyph) + " " + check.Name
	if timing := verifyCheckTiming(check, now); timing != "" {
		line += " " + subtleStyle.Render(timing)
	}
	return fit(line, width)
}

// renderGateCard draws the terminal DAG node that summarizes reviewer
// convergence. It shares the agent cards' height so the row stays aligned.
func (m *dashModel) renderGateCard(width int) string {
	summary := m.gateSummary()
	status, statusStyle, borderColor := m.gateState(summary)

	room := max(width-4, 1)
	lines := make([]string, 0, cardBodyHeight)
	lines = append(lines, statusStyle.Render(fit(status, room)))
	lines = append(lines, subtleStyle.Render(fit(fmt.Sprintf(
		"approved %d · issues %d",
		summary.approved, summary.issues,
	), room)))
	detail := "gate opens after verify"
	if m.maxRounds > 1 && m.round > 0 {
		detail = fmt.Sprintf("round %d/%d", m.round, m.maxRounds)
	}
	if m.reworking() {
		detail = fmt.Sprintf("loopback · Round %d: Fixing", m.round)
	}
	lines = append(lines, subtleStyle.Render(fit(detail, room)))
	for len(lines) < cardBodyHeight {
		lines = append(lines, "")
	}

	rendered := idleStyle.BorderForeground(borderColor).Width(width).Height(cardBodyHeight).Render(
		strings.Join(lines[:cardBodyHeight], "\n"),
	)
	renderedLines := strings.Split(rendered, "\n")
	if len(renderedLines) > 0 {
		top := cardTop("[Σ] Gate Consensus", width)
		renderedLines[0] = lipgloss.NewStyle().Foreground(borderColor).Render(top)
	}
	return strings.Join(renderedLines, "\n")
}

// cardBody fills the four content lines shared by every card. Prose stays in
// the Live Inspector; a card carries status, usage, throughput, and verdicts.
func (m *dashModel) cardBody(agent agentCard, width int) string {
	room := max(width-4, 1)
	lines := make([]string, 0, cardBodyHeight)
	lines = append(lines, m.cardStatusLine(agent, room))
	lines = append(lines, subtleStyle.Render(fit(m.usageLine(agent), room)))
	if agent.index == 0 {
		lines = append(lines, fit(m.workerStepLine(agent), room))
		lines = append(lines, subtleStyle.Render(fit(m.workerContextLine(), room)))
	} else {
		lines = append(lines, fit(m.verdictLine(agent), room))
		extra := ""
		if agent.reviews > 0 {
			extra = fmt.Sprintf("Reviewed %d · %d approved", agent.reviews, agent.approvals)
		}
		lines = append(lines, subtleStyle.Render(fit(extra, room)))
	}
	for len(lines) < cardBodyHeight {
		lines = append(lines, "")
	}
	return strings.Join(lines[:cardBodyHeight], "\n")
}

// workerStepLine formats the worker's current doing step or detail for line 3.
func (m *dashModel) workerStepLine(agent agentCard) string {
	if doing := stripWorktreeRoot(agent.doing, m.worktree); doing != "" {
		return subtleStyle.Render("Step: ") + doing
	}
	if agent.detail != "" {
		return subtleStyle.Render(agent.detail)
	}
	return ""
}

// workerContextLine formats the active task and round context for line 4.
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

// cardStatusLine right-aligns the throughput sparkline beside the agent state.
func (m *dashModel) cardStatusLine(agent agentCard, width int) string {
	status := m.agentStatus(agent)
	spark := ""
	if !agent.usage.Empty() || len(agent.throughput.samples) > 0 {
		spark = barStyle.Render(agent.throughput.render())
	}
	if spark == "" {
		return fit(status, width)
	}
	return planLine(status, spark, width)
}

// verdictPillLimit keeps a long run's verdict history from crowding a card.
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
	findings := subtleStyle.Render(fmt.Sprintf("%d Issues", agent.issues))
	pills := m.verdictPills(agent)
	if pills == "" {
		return findings
	}
	return pills + " " + findings
}

// cardTop draws a top border with the card's name and hotkey inside it.
func cardTop(title string, width int) string {
	room := max(width-3, 1)
	label := " " + title + " "
	if lipgloss.Width(label) > room {
		// On narrow cards, trade the trailing space for the last title rune
		// instead of clipping the name.
		label = " " + title
	}
	label = fit(label, room)
	fill := max(width-3-lipgloss.Width(label), 0)
	return "╭─" + label + strings.Repeat("─", fill) + "╮"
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

// formatTokens shortens a token count for a card.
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
	for _, line := range lines {
		text := stripWorktreeRoot(line.text, m.worktree)
		if line.count > 1 {
			text = fmt.Sprintf("%s ×%d", text, line.count)
		}
		prefix := subtleStyle.Render(line.at.Format("15:04:05") + " ")
		tag := labelStyle.Render(fit(line.role, 10))
		body := activityNote(line.kind, fit(text, max(width-20, 8)))
		b.WriteString(prefix + tag + " " + body)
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

func renderVerifyTail(tail string, width int) []string {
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
	if len(trimmed) == 0 {
		return nil
	}
	if len(trimmed) > verifyTailMaxLines {
		trimmed = trimmed[len(trimmed)-verifyTailMaxLines:]
	}
	lines := make([]string, 0, len(trimmed))
	for _, line := range trimmed {
		lines = append(lines, failStyle.Render(fit("    "+line, width)))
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
	budget := m.compactDrawerRows(width)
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

// dashHint renders a dashboard footer keybinding as a keyPillStyle badge plus
// a muted action label.
func dashHint(key, action string) string {
	return keyPillStyle.Render(key) + hintStyle.Render(" "+action)
}

// renderFooter draws the keys, a live hold, and the stop reason.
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
		pills := make([]string, 0, 7)
		pills = append(pills, dashHint("ctrl+c", "quit"))
		if m.opts.HostedAgents {
			// Herdr's native panes own attach, pinning, focus, and scrolling.
			if !m.compactViewport() {
				if m.usagePane {
					pills = append(pills, dashHint("u", "activity"))
				} else {
					pills = append(pills, dashHint("u", "usage"))
				}
			}
		} else {
			if m.opts.OpenSession != nil {
				pills = append(pills, dashHint("a", "attach"))
			}
			pills = append(pills, dashHint("1-9", "pin"))
			if m.view == viewFocus {
				pills = append(pills, dashHint("esc", "overview"), dashHint("j/k", "scroll"), dashHint("f", "follow"))
			} else {
				pills = append(pills, dashHint("v", "focus"))
				if !m.compactViewport() {
					if m.usagePane {
						pills = append(pills, dashHint("u", "activity"))
					} else {
						pills = append(pills, dashHint("u", "usage"))
					}
				}
				if !m.opts.PickPhases && len(m.opts.Roster) == 0 {
					pills = append(pills, dashHint("j/k", "scroll"), dashHint("f", "follow"))
				}
			}
		}
		keysLine := strings.Join(pills, "  ")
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
