package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// apply folds one event into the model.
func (m *dashModel) apply(event orchestrate.Event) {
	m.applyPosition(event)
	m.applyLane(event)
	m.touchAgentEvent(event)
	switch event.Kind {
	case orchestrate.EventRunStarted, orchestrate.EventRoles, orchestrate.EventPhaseStarted:
		m.applyLineup(event)
	case orchestrate.EventTaskStarted, orchestrate.EventWorkerStarted, orchestrate.EventWorkerDone,
		orchestrate.EventVerifyStarted, orchestrate.EventVerifyDone,
		orchestrate.EventReviewStarted, orchestrate.EventReviewDone,
		orchestrate.EventApproved, orchestrate.EventFeedback:
		m.applyTask(event)
	case orchestrate.EventHandoffStart, orchestrate.EventHandoffDone:
		m.applyHandoff(event)
	case orchestrate.EventReviewSkipped:
		m.applyReviewSkip(event)
	case orchestrate.EventSession:
		m.applySession(event)
	case orchestrate.EventUsage:
		m.applyUsage(event)
	case orchestrate.EventStopped, orchestrate.EventDone:
		m.applyFinish(event)
	case orchestrate.EventLog:
		m.pushNote(event.Detail, event.Note, event.Log)
		if !event.AgentRole.IsZero() {
			m.setDoing(event.Agent, event.Log)
			m.recordInspectorLog(event)
		}
	}
}

// applyLane keeps one row per running parallel lane. A lane's handoff done
// event retires its row; a stopped run clears every row.
func (m *dashModel) applyLane(event orchestrate.Event) {
	if event.Lane == 0 {
		return
	}
	if event.Kind == orchestrate.EventHandoffDone {
		delete(m.lanes, event.Lane)
		return
	}
	row := m.lanes[event.Lane]
	if row == nil {
		row = &laneRow{}
		m.lanes[event.Lane] = row
	}
	if event.Phase != 0 {
		row.phase = event.Phase
	}
	if event.PhaseName != "" {
		row.phaseName = event.PhaseName
	}
	if event.Task != 0 {
		row.task = event.Task
	}
	if event.TaskText != "" {
		row.taskText = event.TaskText
	}
	if event.Round != 0 {
		row.round = event.Round
	}
	if event.MaxRounds != 0 {
		row.maxRounds = event.MaxRounds
	}
	// A passing gate sends zero, which clears the count.
	row.verifyFails = event.VerifyFails
	if event.MaxVerifyFails != 0 {
		row.maxVerifyFails = event.MaxVerifyFails
	}
}

// touchAgentEvent remembers when an agent was last heard from, so auto-follow
// can choose between agents that work at the same time.
func (m *dashModel) touchAgentEvent(event orchestrate.Event) {
	if event.AgentRole.IsZero() &&
		event.Kind != orchestrate.EventUsage &&
		event.Kind != orchestrate.EventSession {
		return
	}
	at := event.At
	if at.IsZero() {
		at = m.now()
	}
	for i := range m.agents {
		if m.agents[i].index == event.Agent {
			m.agents[i].lastEvent = at
			return
		}
	}
}

// recordInspectorLog streams one agent log line into its inspector buffer.
func (m *dashModel) recordInspectorLog(event orchestrate.Event) {
	if event.AgentRole.IsZero() {
		return
	}
	buffer := m.inspector(event.Agent)
	at := event.At
	if at.IsZero() {
		at = m.now()
	}
	switch event.Note {
	case harness.NoteAction:
		verb, arg := splitVerb(event.Log)
		buffer.addTool(inspectorToolEntry{at: at, verb: verb, arg: arg})
	case harness.NoteText:
		buffer.addThought(at, event.Log)
	case harness.NoteError:
		verb, arg := splitVerb(event.Log)
		buffer.addTool(inspectorToolEntry{at: at, verb: verb, arg: arg, failed: true})
	}
}

// applyPosition updates the fields every event carries.
func (m *dashModel) applyPosition(event orchestrate.Event) {
	if event.Change != "" {
		m.change = event.Change
	}
	if event.Mode != "" && m.profile == "" {
		m.profile = event.Mode
	}
	if event.Phase != 0 {
		m.phase = event.Phase
	}
	if event.PhaseName != "" {
		m.phaseName = event.PhaseName
	}
	if event.Task != 0 {
		m.task = event.Task
	}
	if event.TaskText != "" {
		m.taskText = event.TaskText
	}
	if event.Round != 0 {
		m.round = event.Round
	}
	if event.MaxRounds != 0 {
		m.maxRounds = event.MaxRounds
	}
	// A passing gate sends zero, which clears the count.
	m.verifyFails = event.VerifyFails
	if event.MaxVerifyFails != 0 {
		m.maxVerifyFails = event.MaxVerifyFails
	}
	if event.Plan != nil {
		m.plan = event.Plan
	}
	if event.Kind == orchestrate.EventRunStarted && event.Detail != "" {
		m.worktree = event.Detail
	}
	if !event.Roles.Worker.IsZero() {
		reset := event.Kind == orchestrate.EventPhaseStarted ||
			event.Kind == orchestrate.EventRoles ||
			event.Kind == orchestrate.EventRunStarted
		m.setRoles(event.Roles, reset)
	}
}

// applyLineup handles a run, agent, or phase change.
func (m *dashModel) applyLineup(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventRunStarted:
		m.pushLog("gv", "run started · "+rolesSummary(event.Roles))
	case orchestrate.EventRoles:
		m.pushLog("gv", "agents changed · "+rolesSummary(event.Roles))
	case orchestrate.EventPhaseStarted:
		m.pushLog("gv", "phase started · "+PhaseLabel(event.Phase, event.PhaseName))
	}
}

// applyTask handles one step of a task.
func (m *dashModel) applyTask(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventTaskStarted:
		m.beginTaskStat()
		m.resetAgents()
		m.stage = stageWorker
		m.verify = ""
		m.changesRequested = false
		m.passing = -1
	case orchestrate.EventWorkerStarted:
		m.ensureTaskStat()
		m.setAgent(event.Agent, orchestrate.AgentWorking, event.Detail)
		m.stage = stageWorker
		m.passing = -1
	case orchestrate.EventWorkerDone:
		m.setAgent(event.Agent, orchestrate.AgentPassed, event.Detail)
		m.startPassing(0)
	case orchestrate.EventVerifyStarted:
		m.ensureTaskStat()
		m.stage = stageVerify
		m.verify = "running"
		m.startPassing(0)
	case orchestrate.EventVerifyDone:
		m.applyVerify(event)
	case orchestrate.EventReviewStarted:
		m.ensureTaskStat()
		m.setAgent(event.Agent, orchestrate.AgentWorking, event.Detail)
		m.stage = stageReview
		m.startPassing(1)
	case orchestrate.EventReviewDone:
		m.applyReview(event)
	case orchestrate.EventApproved:
		m.finishTaskStat()
		m.stage = stageApproved
		m.changesRequested = false
		m.resetAgentsToPassed()
		m.startPassing(2)
		m.pushLog("gv", "task approved")
	case orchestrate.EventFeedback:
		m.stage = stageWorker
		m.verify = event.Verify
		m.changesRequested = true
		m.passing = -1
		m.pushLog("gv", fmt.Sprintf("round %d did not pass; sending feedback", m.round))
	}
}

// applyVerify records a verify result and moves the pipeline.
func (m *dashModel) applyVerify(event orchestrate.Event) {
	m.verify = event.Verify
	if strings.HasPrefix(event.Verify, "failed") {
		m.stage = stageVerify
		m.pushLog("gv", "verify failed")
		return
	}
	m.stage = stageReview
	m.pushLog("gv", "verify passed")
	m.startPassing(1)
}

// applyReview records one reviewer's verdict.
func (m *dashModel) applyReview(event orchestrate.Event) {
	m.setAgent(event.Agent, event.State, "")
	m.setFindings(event.Agent, event.Blockers, event.Nits, event.Detail)
	m.recordReview(event.Agent, event.State, event.Blockers, event.Nits)
	m.recordVerdict(event)
	switch event.State {
	case orchestrate.AgentPassed:
		m.pushLog(fmt.Sprintf("reviewer-%d", event.Agent), "approved")
	case orchestrate.AgentFailed:
		m.pushLog(fmt.Sprintf("reviewer-%d", event.Agent),
			fmt.Sprintf("%d blocker(s)", event.Blockers))
	}
	if event.State == orchestrate.AgentPassed && m.allReviewersPassed() {
		m.stage = stageApproved
		m.startPassing(2)
	}
	if event.State == orchestrate.AgentFailed {
		m.stage = stageReview
		m.changesRequested = true
		m.passing = -1
	}
}

// applyReviewSkip records a reviewer turn the binary skipped because the diff
// held only tests and docs. It still moves the pipeline past review, so the
// skip is visible instead of looking like a stall.
func (m *dashModel) applyReviewSkip(event orchestrate.Event) {
	m.ensureTaskStat()
	m.skippedReviews++
	m.stage = stageApproved
	m.startPassing(2)
	reason := event.Detail
	if reason == "" {
		reason = "tests and docs only"
	}
	m.pushLog("gv", "review skipped · "+reason)
}

// recordReview keeps a reviewer's cumulative count and last verdict.
func (m *dashModel) recordReview(index int, state orchestrate.AgentState, blockers, nits int) {
	for i := range m.agents {
		agent := &m.agents[i]
		if agent.index != index || index == 0 {
			continue
		}
		agent.reviews++
		if state == orchestrate.AgentPassed {
			agent.approvals++
			agent.lastVerdict = "Last: ✓ approved " + m.taskLabel()
			return
		}
		agent.lastVerdict = fmt.Sprintf("Last: ✗ requested changes (%s)", noteCount(blockers+nits))
		return
	}
}

// recordVerdict keeps one reviewer's decision in their inspector.
func (m *dashModel) recordVerdict(event orchestrate.Event) {
	if event.Agent == 0 {
		return
	}
	at := event.At
	if at.IsZero() {
		at = m.now()
	}
	m.inspector(event.Agent).addVerdict(taskVerdict{
		at:       at,
		phase:    m.phase,
		task:     m.task,
		round:    m.round,
		approved: event.State == orchestrate.AgentPassed,
		blockers: event.Blockers,
		nits:     event.Nits,
	})
}

// taskLabel names the current task for a card.
func (m *dashModel) taskLabel() string {
	if m.task <= 0 {
		return "the task"
	}
	return fmt.Sprintf("task %d", m.task)
}

// noteCount renders a finding count with the right singular or plural noun.
func noteCount(count int) string {
	if count == 1 {
		return "1 note"
	}
	return fmt.Sprintf("%d notes", count)
}

// applyHandoff handles the phase-end handoff.
func (m *dashModel) applyHandoff(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventHandoffStart:
		m.stage = stageHandoff
		m.passing = -1
		m.pushLog("gv", "writing the phase handoff")
	case orchestrate.EventHandoffDone:
		m.stage = stageApproved
		m.pushLog("gv", "handoff written")
	}
}

// applySession records which conversation an agent is using, so a person can
// open it from the dashboard.
func (m *dashModel) applySession(event orchestrate.Event) {
	if event.Dir != "" {
		m.worktree = event.Dir
	}
	for i := range m.agents {
		if m.agents[i].index == event.Agent {
			m.agents[i].session = event.Session
			m.agents[i].dir = event.Dir
			return
		}
	}
}

// applyUsage adds one token and cost delta to an agent's totals.
func (m *dashModel) applyUsage(event orchestrate.Event) {
	usage := event.Usage
	m.addTaskUsage(usage)
	for i := range m.agents {
		if m.agents[i].index != event.Agent {
			continue
		}
		m.agents[i].tokensIn += usage.InputTokens
		m.agents[i].tokensOut += usage.OutputTokens
		at := event.At
		if at.IsZero() {
			at = m.now()
		}
		m.agents[i].throughput.add(at, m.agents[i].tokensOut)
		if usage.HasCost {
			m.agents[i].cost += usage.CostUSD
			m.agents[i].hasCost = true
		}
		if usage.InputTokens > 0 || usage.OutputTokens > 0 || usage.HasCost {
			m.agents[i].hasUsage = true
		}
		return
	}
}

// applyFinish handles a stopped or finished run.
func (m *dashModel) applyFinish(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventStopped:
		m.stopped = true
		m.finished = true
		m.stopReason = event.Detail
		m.pauseTaskStat()
		m.stage = stageFailed
		m.passing = -1
		clear(m.lanes)
		m.pushLog("gv", "stopped · "+event.Detail)
	case orchestrate.EventDone:
		m.finished = true
		m.stage = stageApproved
		m.passing = -1
		clear(m.lanes)
		m.pushLog("gv", "run complete")
	}
}

// setAgent records one agent's state and detail.
func (m *dashModel) setAgent(index int, state orchestrate.AgentState, detail string) {
	for i := range m.agents {
		if m.agents[i].index != index {
			continue
		}
		m.agents[i].state = state
		if detail != "" {
			m.agents[i].detail = detail
		}
		switch state {
		case orchestrate.AgentWorking:
			m.agents[i].started = m.now()
			m.agents[i].doing = ""
			// A fresh turn seeds the throughput window so the first usage
			// report already has a baseline.
			m.agents[i].throughput.add(m.now(), m.agents[i].tokensOut)
		case orchestrate.AgentPassed, orchestrate.AgentFailed, orchestrate.AgentBlocked:
			m.agents[i].finished = m.now()
			if !m.agents[i].started.IsZero() {
				m.agents[i].active += m.agents[i].finished.Sub(m.agents[i].started)
				m.agents[i].started = time.Time{}
			}
		}
	}
}

// setDoing records the agent's latest action.
func (m *dashModel) setDoing(index int, text string) {
	for i := range m.agents {
		if m.agents[i].index == index {
			m.agents[i].doing = text
			return
		}
	}
}

// setFindings records a reviewer's counts.
func (m *dashModel) setFindings(index, blockers, nits int, detail string) {
	for i := range m.agents {
		if m.agents[i].index == index {
			m.agents[i].blockers = blockers
			m.agents[i].nits = nits
			if detail != "" {
				m.agents[i].detail = detail
			}
		}
	}
}

// beginTaskStat starts the clock for a new task.
func (m *dashModel) beginTaskStat() {
	if m.phase == 0 || m.task == 0 {
		return
	}
	m.taskStats[taskKey{m.phase, m.task}] = &taskStat{started: m.now()}
}

// ensureTaskStat returns the current task's stat, creating it when an older
// caller skipped EventTaskStarted.
func (m *dashModel) ensureTaskStat() *taskStat {
	if m.phase == 0 || m.task == 0 {
		return nil
	}
	key := taskKey{m.phase, m.task}
	stat, ok := m.taskStats[key]
	if !ok {
		stat = &taskStat{started: m.now()}
		m.taskStats[key] = stat
	}
	return stat
}

// addTaskUsage adds a spend delta to the current task.
func (m *dashModel) addTaskUsage(usage harness.Usage) {
	if !usage.HasCost {
		return
	}
	stat := m.ensureTaskStat()
	if stat == nil || stat.done {
		return
	}
	stat.cost += usage.CostUSD
	stat.hasCost = true
}

// finishTaskStat stops the clock and marks the current task final.
func (m *dashModel) finishTaskStat() {
	if m.phase == 0 || m.task == 0 {
		return
	}
	key := taskKey{m.phase, m.task}
	stat, ok := m.taskStats[key]
	if !ok {
		stat = &taskStat{}
		m.taskStats[key] = stat
	}
	if !stat.started.IsZero() {
		stat.duration += max(m.now().Sub(stat.started), 0)
	}
	stat.started = time.Time{}
	stat.done = true
}

// pauseTaskStat stops the clock without marking the current task done. A
// stopped run keeps the time it spent on the task.
func (m *dashModel) pauseTaskStat() {
	if m.phase == 0 || m.task == 0 {
		return
	}
	stat, ok := m.taskStats[taskKey{m.phase, m.task}]
	if !ok || stat.done || stat.started.IsZero() {
		return
	}
	stat.duration += max(m.now().Sub(stat.started), 0)
	stat.started = time.Time{}
}

// resetAgents returns every card to idle.
func (m *dashModel) resetAgents() {
	for i := range m.agents {
		m.agents[i].state = orchestrate.AgentIdle
		m.agents[i].detail = ""
		m.agents[i].doing = ""
		m.agents[i].started = time.Time{}
		m.agents[i].finished = time.Time{}
		m.agents[i].blockers = 0
		m.agents[i].nits = 0
	}
}

// resetAgentsToPassed marks the lineup as finished.
func (m *dashModel) resetAgentsToPassed() {
	for i := range m.agents {
		if m.agents[i].state != orchestrate.AgentFailed {
			m.agents[i].state = orchestrate.AgentPassed
		}
	}
}

// allReviewersPassed reports whether every reviewer approved.
func (m *dashModel) allReviewersPassed() bool {
	if len(m.agents) < 2 {
		return true
	}
	for _, agent := range m.agents[1:] {
		if agent.state != orchestrate.AgentPassed {
			return false
		}
	}
	return true
}

// startPassing starts the packet animation for one connector.
func (m *dashModel) startPassing(index int) {
	m.passing = index
	m.passingAt = m.now()
}

// pushLog appends one plain activity line.
func (m *dashModel) pushLog(role, text string) {
	m.pushNote(role, harness.NotePlain, text)
}

// pushNote appends one activity line, collapsing consecutive duplicates and
// keeping a short tail.
func (m *dashModel) pushNote(role string, kind harness.NoteKind, text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if kind == "" {
		kind = harness.NotePlain
	}
	if n := len(m.logs); n > 0 {
		last := &m.logs[n-1]
		if last.role == role && last.kind == kind && last.text == text {
			last.count++
			last.at = m.now()
			return
		}
	}
	m.logs = append(m.logs, activityLine{at: m.now(), role: role, kind: kind, text: text, count: 1})
	if len(m.logs) > 40 {
		m.logs = m.logs[len(m.logs)-40:]
	}
}

// rolesSummary renders a lineup in one activity line.
func rolesSummary(roles orchestrate.Roles) string {
	if roles.Worker.IsZero() {
		return "none"
	}
	parts := []string{"worker " + RoleLabel(roles.Worker)}
	for i, reviewer := range roles.Reviewers {
		parts = append(parts, fmt.Sprintf("r%d %s", i+1, RoleLabel(reviewer)))
	}
	return strings.Join(parts, "  ")
}
