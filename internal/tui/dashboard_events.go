package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// apply folds one event into the model.
func (m *dashModel) apply(event orchestrate.Event) {
	m.applyPosition(event)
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
	case orchestrate.EventCheck:
		m.applyCheck(event)
	case orchestrate.EventUsage:
		m.applyUsage(event)
	case orchestrate.EventStopped, orchestrate.EventDone:
		m.applyFinish(event)
	case orchestrate.EventLog:
		if event.AgentRole.IsZero() || event.Note == harness.NoteError {
			m.pushNote(event.Detail, event.Note, event.Log)
		}
		if !event.AgentRole.IsZero() {
			m.setDoing(event.Agent, event.Note, event.Log)
			m.recordAgentAction(event)
			m.recordInspectorLog(event)
		}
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
		buffer.addEntry(inspectorEntry{at: at, kind: entryTool, verb: verb, arg: arg})
	case harness.NoteText:
		buffer.addThought(at, event.Log)
	case harness.NoteError:
		text := strings.TrimSpace(event.Log)
		if text == "" {
			return
		}
		buffer.addEntry(inspectorEntry{at: at, kind: entryError, text: text, failed: true})
	}
}

// applyPosition updates the fields every event carries.
func (m *dashModel) applyPosition(event orchestrate.Event) {
	if event.Change != "" {
		m.change = event.Change
	}
	if event.RunID != "" {
		m.runID = event.RunID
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
		m.resetStageClock()
		m.pushLog("gv", "run started · "+rolesSummary(event.Roles))
	case orchestrate.EventRoles:
		m.pushLog("gv", "agents changed · "+rolesSummary(event.Roles))
	case orchestrate.EventPhaseStarted:
		m.resetStageClock()
		m.pushLog("gv", "phase started · "+PhaseLabel(event.Phase, event.PhaseName))
	}
}

// resetStageClock restarts the stage timer at a run or phase boundary without
// claiming a pipeline step before its first event arrives.
func (m *dashModel) resetStageClock() {
	m.stageStarted = m.now()
	m.stageStopped = time.Time{}
}

// applyTask handles one step of a task.
func (m *dashModel) applyTask(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventTaskStarted:
		m.startTaskClock()
		m.resetAgents()
		m.clearAlert()
		m.enterStage(stageWorker)
		m.verify = ""
		m.changesRequested = false
		m.passing = -1
	case orchestrate.EventWorkerStarted:
		m.setAgent(event.Agent, orchestrate.AgentWorking, event.Detail)
		m.enterStage(stageWorker)
		m.passing = -1
	case orchestrate.EventWorkerDone:
		m.setAgent(event.Agent, orchestrate.AgentPassed, event.Detail)
		m.startPassing(0)
	case orchestrate.EventVerifyStarted:
		m.startVerify()
		m.enterStage(stageVerify)
		m.verify = "running"
		if event.Lane > 0 {
			delete(m.laneChecks, event.Lane)
		} else {
			m.checks = nil
			m.checksLive = true
		}
		m.startPassing(0)
	case orchestrate.EventVerifyDone:
		m.applyVerify(event)
	case orchestrate.EventReviewStarted:
		m.setAgent(event.Agent, orchestrate.AgentWorking, event.Detail)
		m.enterStage(stageReview)
		m.startPassing(1)
	case orchestrate.EventReviewDone:
		m.applyReview(event)
	case orchestrate.EventApproved:
		m.stopTaskClock()
		m.enterStage(stageApproved)
		m.changesRequested = false
		m.clearAlert()
		m.resetAgentsToPassed()
		m.startPassing(2)
		m.pushLog("gv", "task approved")
	case orchestrate.EventFeedback:
		m.enterStage(stageWorker)
		m.verify = event.Verify
		m.changesRequested = true
		m.passing = -1
		m.setAlert(fmt.Sprintf("round %d did not pass; sending feedback", m.round))
		m.pushLog("gv", fmt.Sprintf("round %d did not pass; sending feedback", m.round))
	}
}

// applyVerify records a verify result and moves the pipeline.
func (m *dashModel) applyVerify(event orchestrate.Event) {
	m.stopVerify()
	m.verify = event.Verify
	if line := m.checkLine(); line != "" {
		m.pushLog("gv", "verify: "+line)
	} else if strings.HasPrefix(event.Verify, "failed") {
		m.pushLog("gv", "verify failed")
	} else {
		m.pushLog("gv", "verify passed")
	}
	if strings.HasPrefix(event.Verify, "failed") {
		m.enterStage(stageVerify)
		m.setAlert("verify " + event.Verify)
		return
	}
	m.clearAlert()
	m.enterStage(stageReview)
	m.checksLive = false
	m.startPassing(1)
}

// applyCheck records one verify's rows as each check starts and ends. Rows for
// a lane stay separate from the sequential cursor's.
func (m *dashModel) applyCheck(event orchestrate.Event) {
	if event.Lane > 0 {
		if m.laneChecks == nil {
			m.laneChecks = make(map[int][]orchestrate.CheckState)
		}
		m.laneChecks[event.Lane] = event.Checks
		return
	}
	m.checks = event.Checks
	m.checksLive = true
}

// checkLine renders the sequential cursor's check rows at the current clock.
func (m *dashModel) checkLine() string {
	return orchestrate.CheckLine(m.checks, m.now())
}

// laneChecksFor returns one lane's check rows, preferring live events over the
// rows the last loaded view carries.
func (m *dashModel) laneChecksFor(lane runview.Lane) []orchestrate.CheckState {
	if live, ok := m.laneChecks[lane.Number]; ok {
		return live
	}
	return lane.Checks
}

// laneCheckLine renders one lane's check rows, preferring live events over the
// rows the last loaded view carries.
func (m *dashModel) laneCheckLine(lane runview.Lane) string {
	return orchestrate.CheckLine(m.laneChecksFor(lane), m.now())
}

// activeChecks returns the check rows for the active verification scope:
// Final Gate checks when in Final Gate, the focused or active parallel lane's
// checks, or the sequential cursor's checks.
func (m *dashModel) activeChecks() []orchestrate.CheckState {
	if m.runView != nil && m.runView.Final != nil && m.runView.Final.Stage != "" {
		if m.stage == stageVerify && m.checksLive {
			return m.checks
		}
		if len(m.runView.Final.Checks) > 0 {
			return m.runView.Final.Checks
		}
		if len(m.checks) > 0 {
			return m.checks
		}
		return nil
	}
	if running := m.runningLanes(); len(running) > 0 {
		if idx := m.focusIndex(); idx >= 0 && idx < len(m.agents) {
			if dir := m.agents[idx].dir; dir != "" {
				for _, lane := range running {
					if lane.Worktree == dir {
						if rows := m.laneChecksFor(lane); len(rows) > 0 {
							return rows
						}
					}
				}
			}
		}
		for _, lane := range running {
			if rows := m.laneChecksFor(lane); hasRunningOrFailedCheck(rows) {
				return rows
			}
		}
		for _, lane := range running {
			if rows := m.laneChecksFor(lane); len(rows) > 0 {
				return rows
			}
		}
	}
	if len(m.checks) > 0 {
		return m.checks
	}
	if len(m.laneChecks) > 0 {
		lanes := make([]int, 0, len(m.laneChecks))
		for n := range m.laneChecks {
			lanes = append(lanes, n)
		}
		slices.Sort(lanes)
		for _, n := range lanes {
			if hasRunningOrFailedCheck(m.laneChecks[n]) {
				return m.laneChecks[n]
			}
		}
		return m.laneChecks[lanes[0]]
	}
	return nil
}

// hasRunningOrFailedCheck reports whether any check row is currently running
// or failed.
func hasRunningOrFailedCheck(checks []orchestrate.CheckState) bool {
	for _, check := range checks {
		if check.State == orchestrate.CheckRunning || check.State == orchestrate.CheckFailed {
			return true
		}
	}
	return false
}

// verifyLabel words the verify chip, with the live check line when one exists.
func (m *dashModel) verifyLabel() string {
	if line := m.checkLine(); line != "" {
		return "verify " + line
	}
	return "verify"
}

// applyReview records one reviewer's verdict.
func (m *dashModel) applyReview(event orchestrate.Event) {
	m.setAgent(event.Agent, event.State, "")
	m.setIssues(event.Agent, event.Issues, event.Detail)
	m.recordReview(event.Agent, event.State, event.Issues)
	m.recordVerdict(event)
	switch event.State {
	case orchestrate.AgentPassed:
		m.pushLog(fmt.Sprintf("reviewer-%d", event.Agent), "approved")
	case orchestrate.AgentFailed:
		m.pushLog(fmt.Sprintf("reviewer-%d", event.Agent),
			fmt.Sprintf("%d issue(s)", event.Issues))
	}
	if event.State == orchestrate.AgentPassed && m.allReviewersPassed() {
		m.enterStage(stageApproved)
		m.clearAlert()
		m.startPassing(2)
	}
	if event.State == orchestrate.AgentFailed {
		m.enterStage(stageReview)
		m.changesRequested = true
		m.passing = -1
		m.setAlert(fmt.Sprintf("reviewer %d requested changes · %s", event.Agent, issueCount(event.Issues)))
	}
}

// applyReviewSkip records a reviewer turn the binary skipped because the diff
// held only tests and docs. It still moves the pipeline past review, so the
// skip is visible instead of looking like a stall.
func (m *dashModel) applyReviewSkip(event orchestrate.Event) {
	m.skippedReviews++
	m.enterStage(stageApproved)
	m.startPassing(2)
	reason := event.Detail
	if reason == "" {
		reason = "tests and docs only"
	}
	m.pushLog("gv", "review skipped · "+reason)
}

// recordReview keeps a reviewer's cumulative count and last verdict.
func (m *dashModel) recordReview(index int, state orchestrate.AgentState, issues int) {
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
		agent.lastVerdict = fmt.Sprintf("Last: ✗ requested changes (%s)", issueCount(issues))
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
		issues:   event.Issues,
		intent:   event.Intent,
		good:     event.Good,
		items:    event.IssueItems,
	})
}

// taskLabel names the current task for a card.
func (m *dashModel) taskLabel() string {
	if m.task <= 0 {
		return "the task"
	}
	return fmt.Sprintf("task %d", m.task)
}

// issueCount renders a finding count with the right singular or plural noun.
func issueCount(count int) string {
	if count == 1 {
		return "1 issue"
	}
	return fmt.Sprintf("%d issues", count)
}

// applyHandoff handles the phase-end handoff.
func (m *dashModel) applyHandoff(event orchestrate.Event) {
	switch event.Kind {
	case orchestrate.EventHandoffStart:
		m.enterStage(stageHandoff)
		m.passing = -1
		m.pushLog("gv", "writing the phase handoff")
	case orchestrate.EventHandoffDone:
		m.enterStage(stageApproved)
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

// applyUsage adds one token and cost delta to an agent's totals. Task spend
// and time come from the run view, so a usage delta only moves the live card.
func (m *dashModel) applyUsage(event orchestrate.Event) {
	usage := event.Usage
	for i := range m.agents {
		if m.agents[i].index != event.Agent {
			continue
		}
		m.agents[i].usage.Record("", "", usage)
		at := event.At
		if at.IsZero() {
			at = m.now()
		}
		m.agents[i].throughput.add(at, m.agents[i].usage.OutputTokens)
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
		m.blocker = blockerFromEvent(event)
		m.stopTaskClock()
		m.stopVerify()
		m.failedStage = m.stage
		m.stageStopped = m.now()
		m.stage = stageFailed
		m.passing = -1
		m.setAlert("stopped · " + event.Detail)
		m.pushLog("gv", "stopped · "+event.Detail)
	case orchestrate.EventDone:
		m.finished = true
		m.stopVerify()
		m.stageStopped = m.now()
		m.stage = stageApproved
		m.passing = -1
		m.clearAlert()
		m.pushLog("gv", "run complete")
	}
}

// blockerFromEvent maps the stopping lane's event blocker into the view shape
// a display renders, qualifying the role with the lane phase.
func blockerFromEvent(event orchestrate.Event) *runview.Blocker {
	if event.Blocker == nil {
		return nil
	}
	role := event.Blocker.Role
	if event.Lane > 0 {
		role = runview.QualifyRole(role, event.Phase)
	}
	return &runview.Blocker{
		Role:     role,
		Agent:    event.Blocker.Agent,
		Question: event.Blocker.Question,
		Remedy:   event.Blocker.Remedy,
		Lane:     event.Lane,
		Phase:    event.Phase,
		Task:     event.Task,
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
			m.agents[i].activity.turns++
			m.agents[i].activity.action = ""
			m.agents[i].activity.actionAt = time.Time{}
			// A fresh turn seeds the throughput window so the first usage
			// report already has a baseline.
			m.agents[i].throughput.add(m.now(), m.agents[i].usage.OutputTokens)
		case orchestrate.AgentPassed, orchestrate.AgentFailed, orchestrate.AgentBlocked:
			m.agents[i].finished = m.now()
			if !m.agents[i].started.IsZero() {
				m.agents[i].active += m.agents[i].finished.Sub(m.agents[i].started)
				m.agents[i].started = time.Time{}
			}
		}
	}
}

// setDoing records the agent's latest non-empty action or cleaned thought.
func (m *dashModel) setDoing(index int, note harness.NoteKind, text string) {
	if note == harness.NoteText {
		text = cleanThoughtFragment(text)
	} else {
		text = strings.TrimSpace(text)
	}
	if text == "" {
		return
	}
	for i := range m.agents {
		if m.agents[i].index == index {
			m.agents[i].doing = text
			return
		}
	}
}

// recordAgentAction folds one NoteAction into the agent's current-task tool
// counts and latest action timestamp for the NOW status block.
func (m *dashModel) recordAgentAction(event orchestrate.Event) {
	if event.Note != harness.NoteAction {
		return
	}
	text := strings.TrimSpace(event.Log)
	if text == "" {
		return
	}
	at := event.At
	if at.IsZero() {
		at = m.now()
	}
	verb, arg := splitVerb(text)
	lowerVerb := strings.ToLower(verb)
	for i := range m.agents {
		if m.agents[i].index != event.Agent {
			continue
		}
		act := &m.agents[i].activity
		act.action = text
		act.actionAt = at
		act.tools++
		switch lowerVerb {
		case "edit", "write", "patch", "create", "delete", "rm", "mv", "rename", "apply":
			act.edits++
			if file := firstActionPath(arg); file != "" {
				if act.editedFiles == nil {
					act.editedFiles = make(map[string]struct{})
				}
				act.editedFiles[file] = struct{}{}
			}
		case "run", "bash", "sh", "exec", "cmd", "shell", "test":
			act.cmds++
		case "read", "view", "open", "grep", "rg", "search", "find", "glob", "ls", "list":
			act.reads++
		}
		return
	}
}

// firstActionPath extracts the leading path token from an edit/write argument.
func firstActionPath(arg string) string {
	fields := strings.Fields(arg)
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], "`'\",:")
}

// setIssues records a reviewer's issue count.
func (m *dashModel) setIssues(index, issues int, detail string) {
	for i := range m.agents {
		if m.agents[i].index == index {
			m.agents[i].issues = issues
			if detail != "" {
				m.agents[i].detail = detail
			}
		}
	}
}

// startTaskClock starts the current task's turn timer.
func (m *dashModel) startTaskClock() {
	m.taskClock = m.now()
	m.taskClockStopped = time.Time{}
}

// stopTaskClock freezes the current task's turn timer. It leaves an already
// frozen clock alone, so the first stop wins.
func (m *dashModel) stopTaskClock() {
	if m.taskClock.IsZero() || !m.taskClockStopped.IsZero() {
		return
	}
	m.taskClockStopped = m.now()
}

// taskElapsed returns the current task's turn time, using the frozen end of a
// stopped or approved task.
func (m *dashModel) taskElapsed() (time.Duration, bool) {
	if m.taskClock.IsZero() {
		return 0, false
	}
	end := m.now()
	if !m.taskClockStopped.IsZero() {
		end = m.taskClockStopped
	}
	return max(end.Sub(m.taskClock), 0), true
}

// resetAgents returns every card to idle.
func (m *dashModel) resetAgents() {
	for i := range m.agents {
		m.agents[i].state = orchestrate.AgentIdle
		m.agents[i].detail = ""
		m.agents[i].doing = ""
		m.agents[i].started = time.Time{}
		m.agents[i].finished = time.Time{}
		m.agents[i].issues = 0
		m.agents[i].activity = agentActivity{}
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
	if kind == harness.NoteWarn || kind == harness.NoteError {
		m.setAlert(text)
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
