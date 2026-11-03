package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/orchestrate"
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

// DashboardOptions configures the live run view.
type DashboardOptions struct {
	Catalog   Catalog
	Change    string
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
	active    time.Duration
	tokensIn  int
	tokensOut int
	cost      float64
	hasCost   bool
	hasUsage  bool
	blockers  int
	nits      int
	// reviews and approvals are cumulative for a reviewer. lastVerdict is
	// their most recent decision on the current task.
	reviews     int
	approvals   int
	lastVerdict string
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

// taskKey identifies one task in the plan.
type taskKey struct {
	phase int
	task  int
}

// taskStat is the live or finished clock and spend for one task.
type taskStat struct {
	started  time.Time
	duration time.Duration
	cost     float64
	hasCost  bool
	done     bool
}

// dashModel is the dashboard state.
type dashModel struct {
	opts DashboardOptions

	change    string
	mode      string
	phase     int
	phaseName string
	task      int
	taskText  string
	round     int
	maxRounds int
	verify    string
	// changesRequested marks a reviewer loopback so the pipeline can explain
	// why the run is on a later round.
	changesRequested bool

	// worktree is the run's working tree. Activity and cards shorten paths
	// inside it before rendering.
	worktree string

	// plan is the change's TODO, and taskStats holds live or saved totals for
	// the tasks the frame has seen.
	plan      []orchestrate.PlanPhase
	taskStats map[taskKey]*taskStat

	roles  orchestrate.Roles
	agents []agentCard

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

	form         *roleForm
	pickResponse chan<- *orchestrate.Roles

	width  int
	height int
	now    func() time.Time
	cancel context.CancelFunc
}

// newDashModel builds the initial dashboard.
func newDashModel(opts DashboardOptions) *dashModel {
	model := &dashModel{
		opts:      opts,
		change:    opts.Change,
		mode:      opts.Mode,
		maxRounds: opts.MaxRounds,
		taskStats: make(map[taskKey]*taskStat),
		passing:   -1,
		started:   opts.Now(),
		now:       opts.Now,
		cancel:    opts.Cancel,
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
		return m, nil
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
		switch key := msg.String(); {
		case key == "ctrl+c" || key == "q":
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
		case key == "a":
			return m, m.attach(m.followAgent())
		case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
			return m, m.attach(int(key[0] - '1'))
		}
	case phasePickMsg:
		m.openPick(msg)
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
	label := PhaseLabel(msg.request.Phase, msg.request.PhaseName)
	form := newRoleForm(formOptions{
		catalog:    m.opts.Catalog,
		initial:    msg.request.Current,
		change:     msg.request.Change,
		mode:       msg.request.Mode,
		phaseLabel: label,
		maxRounds:  msg.request.MaxRounds,
		allowKeep:  true,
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
	m.roles = roles
	m.agents = m.agents[:0]
	add := func(index int, role orchestrate.Role) {
		card := agentCard{index: index, role: role, state: orchestrate.AgentIdle}
		if old, ok := previous[index]; ok && old.role == role {
			// Spend belongs to the role, so a phase boundary keeps it when the
			// lineup stays the same.
			card.active = old.active
			card.tokensIn = old.tokensIn
			card.tokensOut = old.tokensOut
			card.cost = old.cost
			card.hasCost = old.hasCost
			card.hasUsage = old.hasUsage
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
}
