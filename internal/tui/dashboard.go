package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// stage is one step of the task pipeline.
type stage int

const (
	stageWorker stage = iota
	stageVerify
	stageReview
	stageApproved
	stageHandoff
	stageFailed
)

// viewMode selects the dashboard layout.
type viewMode int

const (
	viewOverview viewMode = iota
	viewFocus
)

// DashboardOptions configures the live run view.
type DashboardOptions struct {
	Catalog Catalog
	Change  string
	// Profile is the run profile shown in the HUD. Empty shows nothing.
	Profile string
	// Mode is the legacy run label. Deprecated: use Profile.
	Mode      string
	Roles     orchestrate.Roles
	Roster    []orchestrate.PhaseLineup
	MaxRounds int
	// PickPhases says the boundary picker is available, so the footer can
	// mention it.
	PickPhases bool
	Stdin      io.Reader
	Stdout     io.Writer
	Cancel     context.CancelFunc
	Now        func() time.Time
	// Hold keeps the frame on screen after the run ends until a key is pressed.
	Hold bool
	// OpenSession builds the command that opens a harness UI on an agent's
	// conversation. Nil disables the attach key.
	OpenSession func(harnessName string, req harness.Request) (harness.Command, error)
	// LoadView reloads the run view after a save. Nil disables the view.
	LoadView func(runID string) (*runview.View, error)
	// HostedAgents says the runner shows each agent in its own Herdr pane, so
	// the dashboard renders run status without a Live Inspector.
	HostedAgents bool
}

// Dashboard is the live Bubble Tea run view. It also answers phase role
// requests, so the picker can appear over the running dashboard.
type Dashboard struct {
	program   *tea.Program
	model     *dashModel
	done      chan struct{}
	started   chan struct{}
	startOnce sync.Once
	once      sync.Once
	finished  atomic.Bool
}

// NewDashboard builds a dashboard. Start must be called before Observe.
func NewDashboard(opts DashboardOptions) *Dashboard {
	if opts.Now == nil {
		opts.Now = time.Now
	}
	model := newDashModel(opts)
	program := tea.NewProgram(
		model,
		tea.WithInput(opts.Stdin),
		tea.WithOutput(opts.Stdout),
	)
	return &Dashboard{
		program: program,
		model:   model,
		done:    make(chan struct{}),
		started: make(chan struct{}),
	}
}

// Start runs the dashboard in the background.
func (d *Dashboard) Start() {
	d.startOnce.Do(func() {
		close(d.started)
		go func() {
			_, _ = d.program.Run()
			close(d.done)
		}()
	})
}

// Observe sends one run event to the dashboard.
func (d *Dashboard) Observe(event orchestrate.Event) {
	if event.Kind == orchestrate.EventDone || event.Kind == orchestrate.EventStopped {
		d.finished.Store(true)
	}
	d.program.Send(eventMsg{event: event})
}

// SelectRoles asks for a new lineup without leaving the dashboard. A nil result
// means keep the current agents.
func (d *Dashboard) SelectRoles(ctx context.Context, req orchestrate.RoleRequest) (*orchestrate.Roles, error) {
	response := make(chan *orchestrate.Roles, 1)
	d.program.Send(phasePickMsg{request: req, response: response})
	select {
	case roles := <-response:
		return roles, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.done:
		return nil, errors.New("dashboard closed")
	}
}

// Close stops the dashboard and restores the terminal. A finished run is held
// on screen until a key is pressed, or for 20 seconds.
func (d *Dashboard) Close() {
	d.once.Do(func() {
		select {
		case <-d.started:
		default:
			return
		}
		if d.model.opts.Hold && d.finished.Load() {
			d.program.Send(holdMsg{})
			select {
			case <-d.done:
				return
			case <-time.After(20 * time.Second):
			}
		}
		d.program.Quit()
		<-d.done
	})
}

// eventMsg carries one run event into the Bubble Tea loop.
type eventMsg struct {
	event orchestrate.Event
}

// viewMsg carries one run view load back from the command goroutine.
type viewMsg struct {
	runID string
	view  *runview.View
	err   error
}

// phasePickMsg asks the model to show the role form.
type phasePickMsg struct {
	request  orchestrate.RoleRequest
	response chan<- *orchestrate.Roles
}

// tickMsg advances the spinner and passing packet.
type tickMsg time.Time

// holdMsg asks the model to wait for a key before closing.
type holdMsg struct{}

// attachDoneMsg reports that a person returned from an attached session.
type attachDoneMsg struct {
	role string
	err  error
}

// agentCard is one role's live state.
type agentCard struct {
	index    int
	role     orchestrate.Role
	state    orchestrate.AgentState
	detail   string
	doing    string
	session  string
	dir      string
	started  time.Time
	finished time.Time
	// active is time in completed turns. Add the current turn while working
	// to get the average token speed's denominator.
	active time.Duration
	usage  orchestrate.Usage
	issues int
	// reviews and approvals are cumulative for a reviewer. lastVerdict is
	// their most recent decision on the current task.
	reviews     int
	approvals   int
	lastVerdict string
	// lastEvent is the time of the agent's most recent event, so auto-follow
	// can pick between agents that work at the same time.
	lastEvent time.Time
	// throughput keeps a rolling window of output-token speeds for the roster
	// row's sparkline.
	throughput throughputTracker
	// activity summarizes the agent's current-task tool calls for the NOW block.
	activity agentActivity
}

// agentActivity tracks an agent's current-task action and tool mix without
// retaining a scrolling log.
type agentActivity struct {
	action      string
	actionAt    time.Time
	turns       int
	tools       int
	edits       int
	cmds        int
	reads       int
	editedFiles map[string]struct{}
}

// activityLine is one line in the activity feed. count collapses consecutive
// identical lines.
type activityLine struct {
	at    time.Time
	role  string
	kind  harness.NoteKind
	text  string
	count int
}

// inspectorLogLimit bounds each inspector's verdict buffer. Oldest entries are
// dropped first so a long run cannot grow the dashboard without limit.
const inspectorLogLimit = 200

// inspectorEntryLimit bounds each inspector's chronological stream buffer.
const inspectorEntryLimit = 300

// inspectorThoughtWrapCap bounds how many runes consecutive NoteText tokens
// coalesce into one paragraph entry before starting a new entry.
const inspectorThoughtWrapCap = 240

// inspectorKind identifies one entry in an agent's chronological stream.
type inspectorKind int

const (
	entryTool inspectorKind = iota
	entryThought
	entryError
)

// inspectorEntry is one chronological item in an agent's inspector stream.
type inspectorEntry struct {
	at     time.Time
	kind   inspectorKind
	verb   string
	arg    string
	text   string
	failed bool
}

// taskVerdict is one reviewer decision on one task.
type taskVerdict struct {
	at       time.Time
	phase    int
	task     int
	round    int
	approved bool
	issues   int
	intent   string
	good     []string
	items    []string
}

// agentInspector buffers one agent's live output for the inspector. Entries and
// verdicts evict oldest items first.
type agentInspector struct {
	entries      []inspectorEntry
	verdicts     []taskVerdict
	scrollOffset int
}

// addEntry appends one chronological entry and evicts the oldest past the limit.
func (in *agentInspector) addEntry(entry inspectorEntry) {
	in.entries = append(in.entries, entry)
	if len(in.entries) > inspectorEntryLimit {
		in.entries = in.entries[len(in.entries)-inspectorEntryLimit:]
	}
}

// addVerdict records one reviewer verdict and evicts the oldest past the limit.
func (in *agentInspector) addVerdict(verdict taskVerdict) {
	in.verdicts = append(in.verdicts, verdict)
	if len(in.verdicts) > inspectorLogLimit {
		in.verdicts = in.verdicts[len(in.verdicts)-inspectorLogLimit:]
	}
}

// cleanThoughtFragment trims whitespace and drops punctuation-only or
// markdown-bullet-only streaming tokens.
func cleanThoughtFragment(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return text
		}
	}
	return ""
}

// addThought appends cleaned streaming prose, coalescing consecutive thought
// fragments into the trailing entry up to inspectorThoughtWrapCap unless the
// previous fragment ended sentence/line punctuation or another entry intervened.
func (in *agentInspector) addThought(at time.Time, text string) {
	cleaned := cleanThoughtFragment(text)
	if cleaned == "" {
		return
	}
	if n := len(in.entries); n > 0 && in.entries[n-1].kind == entryThought {
		last := &in.entries[n-1]
		if !endsSentenceOrLine(last.text) &&
			utf8.RuneCountInString(last.text)+1+utf8.RuneCountInString(cleaned) <= inspectorThoughtWrapCap {
			if startsClosingPunctuation(cleaned) {
				last.text += cleaned
			} else {
				last.text += " " + cleaned
			}
			last.at = at
			return
		}
	}
	in.addEntry(inspectorEntry{
		at:   at,
		kind: entryThought,
		text: cleaned,
	})
}

func endsSentenceOrLine(text string) bool {
	if text == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(text)
	switch r {
	case '.', '!', '?', ':', ';', '\n':
		return true
	}
	return false
}

func startsClosingPunctuation(text string) bool {
	if text == "" {
		return false
	}
	r, _ := utf8.DecodeRuneInString(text)
	switch r {
	case ',', '.', '!', '?', ':', ';', ')', ']', '}':
		return true
	}
	return false
}

// dashModel is the dashboard state.
type dashModel struct {
	opts DashboardOptions

	change    string
	profile   string
	phase     int
	phaseName string
	task      int
	taskText  string
	round     int
	maxRounds int
	verify    string
	// checks are the sequential lane's check rows from EventCheck.
	checks []orchestrate.CheckState
	// checksLive marks checks as newer than runView for the active verify, so
	// stale Final.Checks from an earlier attempt do not mask live progress.
	checksLive bool
	// laneChecks maps a 1-based lane number to its check rows from EventCheck.
	laneChecks map[int][]orchestrate.CheckState
	// verifyFails counts gate failures in a row; maxVerifyFails is their limit.
	verifyFails    int
	maxVerifyFails int
	// changesRequested marks a reviewer loopback so the pipeline can explain
	// why the run is on a later round.
	changesRequested bool
	// skippedReviews counts reviewer turns the binary skipped for tests-only
	// or docs-only diffs, so the saving stays visible.
	skippedReviews int

	// worktree is the run's working tree. Activity and the roster shorten paths
	// inside it before rendering.
	worktree string

	// runView is the newest run view, loaded after a save. viewLoading keeps
	// one load in flight; viewStale remembers a trigger that arrived during
	// that load so one follow-up load catches it.
	runView     *runview.View
	viewLoading bool
	viewStale   bool

	// taskClock is the current task's turn timer. It starts on task-started,
	// freezes on approval or stop, and shows only on the current task row. It
	// is not saved; finished task time comes from the run view.
	taskClock        time.Time
	taskClockStopped time.Time

	// stageStarted and stageStopped frame the current pipeline step's timer.
	// verifyStarted and verifyElapsed time verification separately so its own
	// duration survives the move on to review.
	stageStarted  time.Time
	stageStopped  time.Time
	verifyStarted time.Time
	verifyElapsed time.Duration
	// failedStage remembers the stage a stopped run was in, so the Stage bar
	// can still point at the step that failed.
	failedStage stage

	// alertBanner is the newest warning, error, hold, or conflict forecast. It
	// stays on the primary view when the Event Log is hidden.
	alertBanner string

	roles  orchestrate.Roles
	agents []agentCard

	// view is the layout mode, focusedAgent is the inspected agent's slot, and
	// autoFollow points the inspector at whichever agent is working.
	view         viewMode
	focusedAgent int
	autoFollow   bool
	// logPane swaps the primary status body for the full Event Log, and
	// statsPane swaps it for the full Cost & Stats breakdown. They are mutually
	// exclusive; esc or returning to overview clears both.
	logPane    bool
	statsPane  bool
	inspectors map[int]*agentInspector

	stage     stage
	passing   int
	passingAt time.Time
	frame     int

	logs       []activityLine
	started    time.Time
	finished   bool
	stopped    bool
	holding    bool
	stopReason string
	runID      string
	// blocker is the stopped turn's saved question, carried on EventStopped.
	// It is nil for an older run that reported only a stop reason.
	blocker *runview.Blocker

	form         *roleForm
	pickResponse chan<- *orchestrate.Roles

	width  int
	height int
	now    func() time.Time
	cancel context.CancelFunc
}

// newDashModel builds the initial dashboard.
func newDashModel(opts DashboardOptions) *dashModel {
	profile := opts.Profile
	if profile == "" {
		profile = opts.Mode
	}
	model := &dashModel{
		opts:         opts,
		change:       opts.Change,
		profile:      profile,
		maxRounds:    opts.MaxRounds,
		inspectors:   make(map[int]*agentInspector),
		autoFollow:   true,
		passing:      -1,
		started:      opts.Now(),
		stageStarted: opts.Now(),
		now:          opts.Now,
		cancel:       opts.Cancel,
	}
	model.setRoles(opts.Roles, true)
	return model
}

// Init starts the animation tick.
func (m *dashModel) Init() tea.Cmd {
	return tick()
}

// tick schedules the next animation frame.
func tick() tea.Cmd {
	return tea.Tick(100*time.Millisecond, func(at time.Time) tea.Msg {
		return tickMsg(at)
	})
}

// Update handles events, keys, ticks, and the embedded role form.
func (m *dashModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
		m.height = size.Height
		if m.form != nil {
			m.form.width = size.Width
			m.form.height = size.Height
		}
	}

	if _, ok := msg.(tickMsg); ok {
		m.frame++
		if m.passing >= 0 && m.now().Sub(m.passingAt) > 700*time.Millisecond {
			m.passing = -1
		}
		return m, tick()
	}

	switch typed := msg.(type) {
	case eventMsg:
		if m.form != nil &&
			(typed.event.Kind == orchestrate.EventStopped || typed.event.Kind == orchestrate.EventDone) {
			m.cancelForm()
		}
		m.apply(typed.event)
		if typed.event.Kind == orchestrate.EventState {
			return m, m.requestView(typed.event.RunID)
		}
		return m, nil
	case viewMsg:
		return m, m.applyView(typed)
	case holdMsg:
		if m.finished || m.stopped {
			m.holding = true
			return m, nil
		}
		return m, tea.Quit
	case attachDoneMsg:
		if typed.err != nil {
			m.pushNote("gv", harness.NotePlain, "attached "+typed.role+" session ended: "+typed.err.Error())
		} else {
			m.pushNote("gv", harness.NotePlain, "returned from "+typed.role+" session")
		}
		return m, nil
	}

	if m.form != nil {
		if key, ok := msg.(tea.KeyPressMsg); ok && key.String() == "ctrl+c" {
			m.cancelForm()
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		}
		cmd := m.form.Update(msg)
		if m.form.finished {
			m.finishForm()
		}
		return m, cmd
	}

	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		if m.holding {
			return m, tea.Quit
		}
		return m.handleKey(msg.String())
	case phasePickMsg:
		m.openPick(msg)
	}
	return m, nil
}

// requestView starts a run view load unless one is already in flight. A
// trigger during a load marks the view stale so one follow-up load catches it.
func (m *dashModel) requestView(runID string) tea.Cmd {
	if m.opts.LoadView == nil {
		return nil
	}
	if m.viewLoading {
		m.viewStale = true
		return nil
	}
	return m.loadView(runID)
}

// loadView runs one view load in Bubble Tea's command goroutine.
func (m *dashModel) loadView(runID string) tea.Cmd {
	m.viewLoading = true
	m.viewStale = false
	load := m.opts.LoadView
	return func() tea.Msg {
		view, err := load(runID)
		return viewMsg{runID: runID, view: view, err: err}
	}
}

// applyView stores a loaded view and starts the follow-up load a stale trigger
// asked for. A failed load keeps the previous view and leaves the next trigger
// to retry.
func (m *dashModel) applyView(msg viewMsg) tea.Cmd {
	m.viewLoading = false
	if msg.err != nil {
		m.viewStale = false
		m.pushNote("gv", harness.NotePlain, "run view: "+msg.err.Error())
		return nil
	}
	if msg.view != nil {
		m.runView = msg.view
		if m.stage != stageVerify {
			m.checksLive = false
		}
		m.refreshViewAlert()
	}
	if m.viewStale {
		return m.loadView(msg.runID)
	}
	return nil
}

// handleKey applies one dashboard key. It returns a command when the key hands
// the terminal to an agent or closes the dashboard.
func (m *dashModel) handleKey(key string) (tea.Model, tea.Cmd) {
	if m.opts.HostedAgents {
		// Native Herdr panes own agent navigation. Only quitting and the
		// Event Log toggle change the status-only dashboard.
		switch key {
		case "ctrl+c", "q":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case "l":
			m.toggleLog()
		case "s":
			m.toggleStats()
		case "esc":
			m.logPane = false
			m.statsPane = false
		}
		return m, nil
	}
	switch {
	case key == "ctrl+c" || key == "q":
		if m.cancel != nil {
			m.cancel()
		}
		return m, tea.Quit
	case key == "a":
		return m, m.attach(m.followAgent())
	case key == "v":
		m.toggleView()
	case key == "l":
		m.toggleLog()
	case key == "s":
		m.toggleStats()
	case key == "f":
		m.resumeFollow()
	case key == "esc":
		m.logPane = false
		m.statsPane = false
		m.view = viewOverview
		m.resumeFollow()
	case key == "j" || key == "down":
		m.scrollInspector(-1)
	case key == "k" || key == "up":
		m.scrollInspector(1)
	case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
		m.pinAgent(int(key[0] - '1'))
	}
	return m, nil
}

// finishForm sends the form's result and returns to the dashboard.
func (m *dashModel) finishForm() {
	if m.pickResponse != nil {
		m.pickResponse <- m.form.result
		close(m.pickResponse)
	}
	m.form = nil
	m.pickResponse = nil
}

// cancelForm closes the form with a nil answer, which keeps the current roles.
func (m *dashModel) cancelForm() {
	if m.pickResponse != nil {
		m.pickResponse <- nil
		close(m.pickResponse)
	}
	m.form = nil
	m.pickResponse = nil
}

// inspector returns one agent's inspector buffer, creating it on first use.
func (m *dashModel) inspector(index int) *agentInspector {
	if m.inspectors == nil {
		m.inspectors = make(map[int]*agentInspector)
	}
	buffer, ok := m.inspectors[index]
	if !ok {
		buffer = &agentInspector{}
		m.inspectors[index] = buffer
	}
	return buffer
}

// focusedInspector returns the buffer for the agent the inspector shows.
func (m *dashModel) focusedInspector() *agentInspector {
	index := m.focusIndex()
	if index < 0 {
		return &agentInspector{}
	}
	return m.inspector(index)
}

// focusIndex resolves which agent the Live Inspector shows. Auto-follow tracks
// the working agent with the most recent event; a pinned focus keeps its slot.
func (m *dashModel) focusIndex() int {
	if len(m.agents) == 0 {
		return -1
	}
	if !m.autoFollow {
		if m.focusedAgent >= 0 && m.focusedAgent < len(m.agents) {
			return m.focusedAgent
		}
		return 0
	}
	if index := m.mostRecentWorking(); index >= 0 {
		return index
	}
	return m.followAgent()
}

// mostRecentWorking returns the working agent whose latest event is newest, or
// -1 when no agent is working.
func (m *dashModel) mostRecentWorking() int {
	best := -1
	var bestAt time.Time
	for i, agent := range m.agents {
		if agent.state != orchestrate.AgentWorking {
			continue
		}
		if best < 0 || agent.lastEvent.After(bestAt) {
			best = i
			bestAt = agent.lastEvent
		}
	}
	return best
}

// followAgent picks the agent a person most likely wants to see: one that is
// blocked, then one that is working, then the worker.
func (m *dashModel) followAgent() int {
	if len(m.agents) == 0 {
		return -1
	}
	for i, agent := range m.agents {
		if agent.state == orchestrate.AgentBlocked {
			return i
		}
	}
	for i, agent := range m.agents {
		if agent.state == orchestrate.AgentWorking {
			return i
		}
	}
	return 0
}

// toggleView flips between the overview and focused layouts.
func (m *dashModel) toggleView() {
	if m.view == viewFocus {
		m.view = viewOverview
		return
	}
	m.logPane = false
	m.statsPane = false
	m.view = viewFocus
}

// toggleLog swaps the primary status body for the tailed Event Log. Focus Mode
// has no room for it, so the key waits until the overview returns.
func (m *dashModel) toggleLog() {
	if m.view != viewOverview {
		return
	}
	m.logPane = !m.logPane
	if m.logPane {
		m.statsPane = false
	}
}

// toggleStats swaps the primary status body for the full Cost & Stats
// breakdown when usage is present. Focus Mode has no room for it.
func (m *dashModel) toggleStats() {
	if m.view != viewOverview || !m.hasStats() {
		return
	}
	m.statsPane = !m.statsPane
	if m.statsPane {
		m.logPane = false
	}
}

// resumeFollow points the inspector back at the active agent and returns its
// stream to the live tail, so a person who scrolled up can rejoin the run.
func (m *dashModel) resumeFollow() {
	m.autoFollow = true
	if index := m.focusIndex(); index >= 0 {
		m.inspector(index).scrollOffset = 0
	}
}

// enterStage moves the pipeline to a stage and restarts its timer when the
// stage actually changes. A repeated event for the same stage leaves the clock
// alone, so a spinner update cannot reset the elapsed time.
func (m *dashModel) enterStage(next stage) {
	if m.stage != next || m.stageStarted.IsZero() {
		m.stageStarted = m.now()
		m.stageStopped = time.Time{}
	}
	m.stage = next
}

// stageElapsed returns time spent in the current stage, frozen once the run
// stops or finishes.
func (m *dashModel) stageElapsed() time.Duration {
	if m.stageStarted.IsZero() {
		return 0
	}
	end := m.now()
	if !m.stageStopped.IsZero() {
		end = m.stageStopped
	}
	return max(end.Sub(m.stageStarted), 0)
}

// startVerify starts the verification timer for a fresh attempt.
func (m *dashModel) startVerify() {
	m.verifyStarted = m.now()
	m.verifyElapsed = 0
}

// stopVerify freezes the verification timer. It leaves an already frozen
// duration alone, so the first stop wins.
func (m *dashModel) stopVerify() {
	if m.verifyStarted.IsZero() || m.verifyElapsed > 0 {
		return
	}
	m.verifyElapsed = max(m.now().Sub(m.verifyStarted), 0)
}

// verifyStageElapsed returns the current or frozen verification duration.
func (m *dashModel) verifyStageElapsed() (time.Duration, bool) {
	if m.verifyElapsed > 0 {
		return m.verifyElapsed, true
	}
	if m.verifyStarted.IsZero() {
		return 0, false
	}
	return max(m.now().Sub(m.verifyStarted), 0), true
}

// setAlert records the newest actionable message for the primary view.
func (m *dashModel) setAlert(text string) {
	text = strings.TrimSpace(text)
	if text != "" {
		m.alertBanner = text
	}
}

// clearAlert drops a stale banner once the condition it warned about clears.
func (m *dashModel) clearAlert() {
	m.alertBanner = ""
}

// refreshViewAlert raises a loaded hold or conflict forecast onto the primary
// view, so neither signal hides behind the Event Log. A note-raised alert stays
// until a later event clears it.
func (m *dashModel) refreshViewAlert() {
	if m.runView == nil {
		return
	}
	now := m.now()
	if m.runView.Held(now) {
		m.setAlert(m.runView.HoldHeading(now))
		return
	}
	if m.runView.Forecast != nil {
		summary := strings.TrimPrefix(m.runView.Forecast.Summary(), "⚠ ")
		m.setAlert(summary)
	}
}

// pinAgent points the Live Inspector at one agent without leaving the current
// view mode. The pin clears auto-follow so a busy reviewer cannot move the
// inspector.
func (m *dashModel) pinAgent(index int) {
	if index < 0 || index >= len(m.agents) {
		return
	}
	m.focusedAgent = index
	m.autoFollow = false
	m.inspector(index).scrollOffset = 0
}

// attach hands the terminal to one agent's harness UI on its conversation.
func (m *dashModel) attach(index int) tea.Cmd {
	if index < 0 || index >= len(m.agents) {
		return nil
	}
	agent := &m.agents[index]
	role := agentLabel(*agent)
	if m.opts.OpenSession == nil {
		m.pushNote("gv", harness.NoteError, "attaching is not available for this runner")
		return nil
	}
	if agent.session == "" {
		m.pushNote("gv", harness.NotePlain, role+" has no session yet; it appears on the first turn")
		return nil
	}
	command, err := m.opts.OpenSession(agent.role.Harness, harness.Request{
		Dir:         agent.dir,
		Session:     agent.session,
		Model:       m.opts.Catalog.ModelFor(agent.role),
		Permissions: harness.Edit,
		Role:        "attach",
	})
	if err != nil {
		m.pushNote("gv", harness.NoteError, "attach "+role+": "+err.Error())
		return nil
	}
	cmd := exec.CommandContext( //nolint:gosec // adapter-provided argv
		context.Background(),
		command.Bin,
		command.Args...,
	)
	cmd.Dir = agent.dir
	if len(command.Env) > 0 {
		cmd.Env = append(os.Environ(), command.Env...)
	}
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return attachDoneMsg{role: role, err: err}
	})
}

// agentLabel names an agent the way the footer and activity do.
func agentLabel(agent agentCard) string {
	if agent.index == 0 {
		return "worker"
	}
	return fmt.Sprintf("reviewer %d", agent.index)
}

// View renders the dashboard or the role form.
func (m *dashModel) View() tea.View {
	var content string
	if m.form != nil {
		header := titleStyle.Render("Adjust agents")
		content = header + "\n\n" + m.form.View(m.width)
	} else {
		content = m.render()
	}
	view := tea.NewView(content)
	view.AltScreen = true
	view.WindowTitle = "good-vibes: " + m.change
	return view
}

// openPick opens the role form over the dashboard.
func (m *dashModel) openPick(msg phasePickMsg) {
	label := ""
	if !msg.request.Final {
		label = PhaseLabel(msg.request.Phase, msg.request.PhaseName)
	}
	form := newRoleForm(formOptions{
		catalog:     m.opts.Catalog,
		initial:     msg.request.Current,
		change:      msg.request.Change,
		mode:        msg.request.Mode,
		phaseLabel:  label,
		maxRounds:   msg.request.MaxRounds,
		allowKeep:   true,
		gate:        msg.request.Final,
		finalVerify: msg.request.FinalVerify,
	})
	form.width = m.width
	form.height = m.height
	m.form = form
	m.pickResponse = msg.response
}

// setRoles replaces the agent cards. Reset clears their live state.
func (m *dashModel) setRoles(roles orchestrate.Roles, reset bool) {
	previous := make(map[int]agentCard, len(m.agents))
	for _, agent := range m.agents {
		previous[agent.index] = agent
	}
	inspectors := make(map[int]*agentInspector, len(m.inspectors))
	m.roles = roles
	m.agents = m.agents[:0]
	add := func(index int, role orchestrate.Role) {
		card := agentCard{index: index, role: role, state: orchestrate.AgentIdle}
		if old, ok := previous[index]; ok && old.role == role {
			// Spend belongs to the role, so a phase boundary keeps it when the
			// lineup stays the same. Inspector output follows the role too.
			card.active = old.active
			card.usage = old.usage
			card.lastEvent = old.lastEvent
			card.throughput = old.throughput
			if buffer, ok := m.inspectors[index]; ok {
				inspectors[index] = buffer
			}
			if !reset {
				card = old
			}
		}
		m.agents = append(m.agents, card)
	}
	add(0, roles.Worker)
	for i, reviewer := range roles.Reviewers {
		add(i+1, reviewer)
	}
	m.inspectors = inspectors
	if m.focusedAgent >= len(m.agents) {
		m.focusedAgent = 0
	}
}
