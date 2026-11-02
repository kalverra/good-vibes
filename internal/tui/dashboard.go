package tui

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	tea "charm.land/bubbletea/v2"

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
	MaxRounds int
	Stdin     io.Reader
	Stdout    io.Writer
	Cancel    context.CancelFunc
	Now       func() time.Time
	// Hold keeps the frame on screen after the run ends until a key is pressed.
	Hold bool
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

// agentCard is one role's live state.
type agentCard struct {
	index    int
	role     orchestrate.Role
	state    orchestrate.AgentState
	detail   string
	started  time.Time
	finished time.Time
	blockers int
	nits     int
}

// logLine is one activity line.
type logLine struct {
	at   time.Time
	role string
	text string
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

	roles  orchestrate.Roles
	agents []agentCard

	stage     stage
	passing   int
	passingAt time.Time
	frame     int

	logs       []logLine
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
		if msg.String() == "ctrl+c" || msg.String() == "q" {
			if m.cancel != nil {
				m.cancel()
			}
			return m, tea.Quit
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
		if !reset {
			if old, ok := previous[index]; ok && old.role == role {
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
