package tui

import (
	"context"
	"errors"
	"io"

	tea "charm.land/bubbletea/v2"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// ErrCanceled reports that a person dismissed the picker.
var ErrCanceled = errors.New("picker canceled")

// PickOptions configures one standalone picker or start screen.
type PickOptions struct {
	Catalog    Catalog
	Initial    orchestrate.Roles
	Change     string
	Mode       string
	PhaseLabel string
	MaxRounds  int
	Profile    string
	// ProfileName is the run's chosen profile even when the choice's label names
	// a pair instead.
	ProfileName string
	// ProfileSource names where the chosen profile came from, for the header.
	ProfileSource string
	Stdin         io.Reader
	Stdout        io.Writer
	// AllowKeep lets esc mean "keep the current lineup" instead of cancel.
	AllowKeep bool
	// Gate edits the final gate's lineup instead of a phase's.
	Gate bool
	// FinalVerify reports whether the gate has verify commands, so the gate form
	// can warn when no reviewer is left and nothing else will run.
	FinalVerify bool
	// Brief and Start turn the picker into the start screen. Both are nil for
	// the per-phase picker.
	Brief *implement.Brief
	Start *orchestrate.StartPlan
	// GateWarning explains why a new orchestrated run would be refused for
	// having no project checks.
	GateWarning *orchestrate.Warning
	// Resume describes the run a resume preview is continuing.
	Resume *ResumeInfo
	// Plan is the resume plan the form edits. Nil for a new run.
	Plan *orchestrate.ResumePlan
	// Refresh replaces the catalog when background discovery finishes. Nil
	// skips discovery.
	Refresh func(context.Context) (Catalog, error)
}

// pickerModel is the standalone Bubble Tea program around a roleForm.
type pickerModel struct {
	form    *roleForm
	refresh tea.Cmd
	width   int
	height  int
	result  *Selection
}

func (m *pickerModel) Init() tea.Cmd { return m.refresh }

func (m *pickerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = size.Width
		m.height = size.Height
	}
	cmd := m.form.Update(msg)
	if m.form.finished {
		if m.form.result != nil {
			var finalCfg *config.FinalConfig
			if choice, ok := m.form.selectedStyle(); ok {
				finalCfg = choice.FinalConfig
			}
			m.result = &Selection{
				Style:       m.form.styleName(),
				Profile:     m.form.styleProfile(),
				Roles:       *m.form.result,
				Roster:      m.form.resultRoster,
				Final:       m.form.resultFinal,
				Pair:        m.form.resultPair,
				FinalConfig: finalCfg,
				Teams:       m.form.selectionTeams(),
				Plan:        m.form.resultPlan,
			}
		}
		return m, tea.Quit
	}
	return m, cmd
}

func (m *pickerModel) View() tea.View {
	width := m.width
	if width < 40 {
		width = 80
	}
	view := tea.NewView(m.form.View(width))
	view.AltScreen = true
	return view
}

// Pick opens the picker and returns the chosen style and lineup. It returns
// ErrCanceled when a person dismisses it.
func Pick(ctx context.Context, opts PickOptions) (*Selection, error) {
	form := newRoleForm(formOptions{
		catalog:       opts.Catalog,
		initial:       opts.Initial,
		change:        opts.Change,
		mode:          opts.Mode,
		phaseLabel:    opts.PhaseLabel,
		maxRounds:     opts.MaxRounds,
		allowKeep:     opts.AllowKeep,
		gate:          opts.Gate,
		finalVerify:   opts.FinalVerify,
		brief:         opts.Brief,
		start:         opts.Start,
		gateWarning:   opts.GateWarning,
		profile:       opts.Profile,
		profileName:   opts.ProfileName,
		profileSource: opts.ProfileSource,
		resume:        opts.Resume,
		plan:          opts.Plan,
	})
	if form.currentMaxRounds() < 1 {
		return nil, errors.New("implement.max_rounds must be at least 1")
	}
	model := &pickerModel{form: form, width: 80}
	if opts.Refresh != nil {
		model.refresh = func() tea.Msg {
			catalog, err := opts.Refresh(ctx)
			return catalogMsg{catalog: catalog, err: err}
		}
	}
	program := tea.NewProgram(
		model,
		tea.WithContext(ctx),
		tea.WithInput(opts.Stdin),
		tea.WithOutput(opts.Stdout),
	)
	final, err := program.Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, context.Canceled) {
			return nil, ErrCanceled
		}
		return nil, err
	}
	result, ok := final.(*pickerModel)
	if !ok || result.result == nil {
		return nil, ErrCanceled
	}
	return result.result, nil
}

// PickForPhase is the in-dashboard form of Pick. It returns nil when a person
// chooses to keep the current lineup.
func PickForPhase(ctx context.Context, opts PickOptions) (*orchestrate.Roles, error) {
	selection, err := Pick(ctx, PickOptions{
		Catalog:     opts.Catalog,
		Initial:     opts.Initial,
		Change:      opts.Change,
		Mode:        opts.Mode,
		PhaseLabel:  opts.PhaseLabel,
		MaxRounds:   opts.MaxRounds,
		Profile:     opts.Profile,
		AllowKeep:   true,
		Gate:        opts.Gate,
		FinalVerify: opts.FinalVerify,
		Refresh:     opts.Refresh,
	})
	if errors.Is(err, ErrCanceled) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	roles := selection.Roles
	return &roles, nil
}
