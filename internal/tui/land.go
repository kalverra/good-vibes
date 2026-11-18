package tui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// LandAction is a choice on the landing screen.
type LandAction string

const (
	// LandMerge merges the run branch into the current checkout.
	LandMerge LandAction = "merge"
	// LandSwitch checks the run branch out in the main workspace.
	LandSwitch LandAction = "switch"
	// LandKeep leaves the work on the run branch without switching.
	LandKeep LandAction = "keep"
	// LandOverwrite backs up stale change files and retries the landing.
	LandOverwrite LandAction = "overwrite"
	// LandStash stashes conflicting local edits, lands, and restores them.
	LandStash LandAction = "stash"
	// LandRecheck re-runs the preflight after a manual fix.
	LandRecheck LandAction = "recheck"
)

// LandFile is one file in a landing problem.
type LandFile struct {
	// Path is repo-relative.
	Path string
	// Reason says why the file blocks the landing.
	Reason string
}

// LandProblem describes why an action stopped and which recovery actions apply.
type LandProblem struct {
	// Action is the action that stopped.
	Action LandAction
	// Summary is one line about what blocked the landing.
	Summary string
	// Files lists the blocking files.
	Files []LandFile
	// CanOverwrite offers to back up stale change files and retry.
	CanOverwrite bool
	// CanStash offers to stash conflicting local edits and retry.
	CanStash bool
	// CanSwitch offers to switch to the run branch after a merge conflict.
	CanSwitch bool
	// Preflight is the fresh view of the tree this problem was built from, so
	// the recovery options count the files they actually act on.
	Preflight *LandPreflight
}

// LandPreflight is the landing status the screen shows. It mirrors the git
// preflight without importing gitx into the TUI.
type LandPreflight struct {
	CurrentBranch  string
	Branch         string
	FastForward    bool
	SafeBackups    []string
	StaleChange    []string
	DirtyConflicts []string
	// SwitchBlockers lists dirty files a switch would overwrite even though a
	// merge leaves them alone, because the main checkout changed them after the
	// branch point.
	SwitchBlockers []string
	UnrelatedDirty int
	BackupDir      string
}

// LandOptions configures the landing screen.
type LandOptions struct {
	// Change is the change slug.
	Change string
	// RunID is the run identifier.
	RunID string
	// Branch is the run branch.
	Branch string
	// Current is the checkout branch before landing.
	Current string
	// Grouping is task, phase, or squash.
	Grouping string
	// Commits is the number of commits the branch holds.
	Commits int
	// Preflight is the status to show.
	Preflight LandPreflight
	// Problem opens the screen directly in the recovery view.
	Problem *LandProblem
	// Cycle replays the branch with a new grouping and returns its commit count.
	// Nil disables the grouping toggle.
	Cycle func(grouping string) (int, error)
	// Signed reports whether the branch's commits are signed.
	Signed bool
	// Sign replays the branch with signed commits and returns its commit count.
	// Nil disables signing.
	Sign func(grouping string) (int, error)
	// Apply performs an action. A nil problem means the action finished; a
	// non-nil problem switches the screen to the recovery view.
	Apply func(LandAction) (*LandProblem, error)
	// Recheck re-runs the preflight after a manual fix.
	Recheck func() (LandPreflight, error)
	Stdin   io.Reader
	Stdout  io.Writer
}

// LandResult is the action that finished the landing screen.
type LandResult struct {
	Action LandAction
}

// landOption is one row on the landing screen.
type landOption struct {
	action LandAction
	label  string
	keys   string
}

// landModel is the landing and recovery screen.
type landModel struct {
	opts      LandOptions
	preflight LandPreflight
	problem   *LandProblem
	grouping  string
	commits   int
	cursor    int
	note      string
	finished  bool
	result    *LandResult
	err       error
}

// Land opens the landing screen. It returns the action that finished it.
func Land(ctx context.Context, opts LandOptions) (*LandResult, error) {
	model := newLandModel(opts)
	program := tea.NewProgram(
		model,
		tea.WithContext(ctx),
		tea.WithInput(opts.Stdin),
		tea.WithOutput(opts.Stdout),
	)
	final, err := program.Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) || errors.Is(err, context.Canceled) {
			return &LandResult{Action: LandKeep}, nil
		}
		return nil, err
	}
	result, ok := final.(*landModel)
	if !ok {
		return nil, ErrCanceled
	}
	if result.err != nil {
		return nil, result.err
	}
	if result.result == nil {
		return &LandResult{Action: LandKeep}, nil
	}
	return result.result, nil
}

// newLandModel builds the screen from its options.
func newLandModel(opts LandOptions) *landModel {
	grouping := opts.Grouping
	if grouping == "" {
		grouping = "task"
	}
	preflight := opts.Preflight
	if opts.Problem != nil && opts.Problem.Preflight != nil {
		preflight = *opts.Problem.Preflight
	}
	return &landModel{
		opts:      opts,
		preflight: preflight,
		problem:   opts.Problem,
		grouping:  grouping,
		commits:   opts.Commits,
	}
}

func (m *landModel) Init() tea.Cmd { return nil }

func (m *landModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		return m, m.handleKey(key)
	}
	return m, nil
}

func (m *landModel) View() tea.View {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Land " + m.opts.Change))
	if m.opts.RunID != "" {
		b.WriteString(subtleStyle.Render("  run " + m.opts.RunID))
	}
	b.WriteString("\n")
	current := m.preflight.CurrentBranch
	if current == "" {
		current = m.opts.Current
	}
	b.WriteString(labelStyle.Render("Branch  ") + valueStyle.Render(m.opts.Branch))
	b.WriteString(subtleStyle.Render(fmt.Sprintf(
		"  ·  %d commit(s)  ·  %s",
		m.commits,
		groupingLabel(m.grouping),
	)))
	b.WriteString("\n")
	b.WriteString(labelStyle.Render("Current ") + valueStyle.Render(current))
	b.WriteString("\n\n")
	b.WriteString(m.statusView())
	b.WriteString("\n")
	for i, option := range m.options() {
		marker := "  "
		style := valueStyle
		if i == m.cursor {
			marker = "› "
			style = selectedStyle
		}
		b.WriteString(marker + style.Render(option.label))
		b.WriteString(hintStyle.Render("  (" + option.keys + ")"))
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString(m.hintsView())
	view := tea.NewView(b.String())
	view.AltScreen = true
	return view
}

// statusView renders the preflight status or the recovery details.
func (m *landModel) statusView() string {
	var b strings.Builder
	if m.problem != nil {
		summary := m.problem.Summary
		if summary == "" {
			summary = "The landing stopped before touching your files."
		}
		b.WriteString(warnStyle.Render("⚠ " + summary))
		b.WriteString("\n")
		for _, file := range m.problem.Files {
			b.WriteString("  " + valueStyle.Render(file.Path) +
				subtleStyle.Render(" — "+file.Reason) + "\n")
		}
	} else {
		current := m.preflight.CurrentBranch
		if current == "" {
			current = m.opts.Current
		}
		blockers := append(append([]string{}, m.preflight.StaleChange...), m.preflight.DirtyConflicts...)
		if len(blockers) == 0 {
			switch {
			case m.preflight.FastForward:
				b.WriteString(okStyle.Render("✓ Ready to fast-forward into " + current))
			case current != "":
				b.WriteString(okStyle.Render("✓ Ready to merge into " + current))
			}
			if m.preflight.FastForward || current != "" {
				b.WriteString("\n")
			}
		}
		if len(m.preflight.SafeBackups) > 0 {
			b.WriteString(subtleStyle.Render(fmt.Sprintf(
				"ℹ %d matching change file(s) will be backed up to %s",
				len(m.preflight.SafeBackups),
				m.preflight.BackupDir,
			)))
			b.WriteString("\n")
		}
		if len(blockers) > 0 {
			b.WriteString(warnStyle.Render(fmt.Sprintf(
				"⚠ %d file(s) in %s have local edits that overlap with %s",
				len(blockers),
				current,
				m.opts.Branch,
			)))
			b.WriteString("\n")
			for _, path := range blockers {
				b.WriteString("  " + valueStyle.Render(path) + "\n")
			}
		}
		switchBlockers := len(m.preflight.SwitchBlockers)
		leftAlone := max(0, m.preflight.UnrelatedDirty-switchBlockers)
		if leftAlone > 0 {
			b.WriteString(subtleStyle.Render(fmt.Sprintf(
				"ℹ %d unrelated dirty file(s) will be left alone",
				leftAlone,
			)))
			b.WriteString("\n")
		}
		if switchBlockers > 0 {
			b.WriteString(warnStyle.Render(fmt.Sprintf(
				"⚠ Switching to %s would need recovery for %d file(s) that %s changed after the branch point",
				m.opts.Branch,
				switchBlockers,
				current,
			)))
			b.WriteString("\n")
		}
	}
	if m.note != "" {
		b.WriteString(subtleStyle.Render(m.note))
		b.WriteString("\n")
	}
	return b.String()
}

// hintsView renders the key hints for the current view.
func (m *landModel) hintsView() string {
	hints := "↑/↓ move · enter choose"
	if m.opts.Cycle != nil && m.problem == nil {
		hints += " · p commit grouping"
	}
	if m.problem != nil {
		hints += " · b keep"
	}
	return hintStyle.Render(hints)
}

// options lists the choices for the current view.
func (m *landModel) options() []landOption {
	if m.problem != nil {
		options := make([]landOption, 0, 5)
		if m.problem.CanOverwrite {
			options = append(options, landOption{
				action: LandOverwrite,
				label: fmt.Sprintf(
					"Overwrite %d stale file(s) in %s/ (backed up to main-backup) and retry",
					len(m.preflight.StaleChange),
					m.opts.Change,
				),
				keys: "o",
			})
		}
		if m.problem.CanStash {
			options = append(options, landOption{
				action: LandStash,
				label: fmt.Sprintf(
					"Stash %d conflicting local file(s), land %s, and pop the stash",
					len(m.preflight.DirtyConflicts),
					m.opts.Branch,
				),
				keys: "s",
			})
		}
		if m.problem.CanSwitch {
			options = append(options, landOption{
				action: LandSwitch,
				label:  "Switch to branch " + m.opts.Branch + " instead",
				keys:   "c",
			})
		}
		if m.problem.CanOverwrite || m.problem.CanStash {
			options = append(options, landOption{
				action: LandRecheck,
				label:  "Re-check working tree",
				keys:   "r",
			})
		}
		options = append(options, landOption{
			action: LandKeep,
			label:  "Keep on branch " + m.opts.Branch + " and exit",
			keys:   "b/esc",
		})
		return options
	}
	return []landOption{
		{action: LandMerge, label: "Merge into " + m.preflight.CurrentBranch, keys: "m"},
		{action: LandSwitch, label: "Switch to branch " + m.opts.Branch, keys: "c"},
		{action: LandKeep, label: "Keep on branch " + m.opts.Branch + " without switching", keys: "b/esc"},
	}
}

// handleKey moves the cursor and chooses an action.
func (m *landModel) handleKey(key tea.KeyPressMsg) tea.Cmd {
	m.note = ""
	switch key.String() {
	case "up", "k":
		m.moveCursor(-1)
	case "down", "j":
		m.moveCursor(1)
	case "enter":
		return m.chooseCurrent()
	case "m":
		return m.choose(LandMerge)
	case "c":
		return m.choose(LandSwitch)
	case "o":
		return m.choose(LandOverwrite)
	case "s":
		return m.choose(LandStash)
	case "r":
		if m.offers(LandRecheck) {
			m.recheck()
		}
	case "p":
		m.cycleGrouping()
	case "b", "l", "esc", "q", "ctrl+c":
		return m.keep()
	}
	return nil
}

// moveCursor moves the selection, wrapping at the ends.
func (m *landModel) moveCursor(delta int) {
	options := m.options()
	if len(options) == 0 {
		return
	}
	m.cursor = (m.cursor + delta + len(options)) % len(options)
}

// chooseCurrent runs the highlighted option.
func (m *landModel) chooseCurrent() tea.Cmd {
	options := m.options()
	if len(options) == 0 {
		return m.keep()
	}
	m.cursor = min(m.cursor, len(options)-1)
	return m.choose(options[m.cursor].action)
}

// choose runs an action when the current view offers it.
func (m *landModel) choose(action LandAction) tea.Cmd {
	if action == LandKeep {
		return m.keep()
	}
	if action == LandRecheck {
		m.recheck()
		return nil
	}
	if !m.offers(action) {
		return nil
	}
	if m.opts.Apply == nil {
		m.err = fmt.Errorf("landing action %q has no handler", action)
		return tea.Quit
	}
	problem, err := m.opts.Apply(action)
	if err != nil {
		m.err = err
		return tea.Quit
	}
	if problem != nil {
		m.problem = problem
		if problem.Preflight != nil {
			m.preflight = *problem.Preflight
		}
		m.cursor = 0
		return nil
	}
	m.result = &LandResult{Action: action}
	m.finished = true
	return tea.Quit
}

// keep finishes the screen without touching the main checkout.
func (m *landModel) keep() tea.Cmd {
	m.result = &LandResult{Action: LandKeep}
	m.finished = true
	return tea.Quit
}

// offers reports whether the current view lists an action.
func (m *landModel) offers(action LandAction) bool {
	for _, option := range m.options() {
		if option.action == action {
			return true
		}
	}
	return false
}

// cycleGrouping replays the branch with the next grouping.
func (m *landModel) cycleGrouping() {
	if m.opts.Cycle == nil || m.problem != nil {
		return
	}
	next := nextGrouping(m.grouping)
	commits, err := m.opts.Cycle(next)
	if err != nil {
		m.note = err.Error()
		return
	}
	m.grouping = next
	m.commits = commits
	m.note = fmt.Sprintf("replayed %d commit(s) %s", commits, groupingLabel(next))
}

// recheck refreshes the preflight after a manual fix.
func (m *landModel) recheck() {
	if m.opts.Recheck == nil || m.problem == nil {
		return
	}
	preflight, err := m.opts.Recheck()
	if err != nil {
		m.note = err.Error()
		return
	}
	m.preflight = preflight
	if len(preflight.StaleChange) == 0 && len(preflight.DirtyConflicts) == 0 {
		m.problem = nil
		m.cursor = 0
		m.note = "the working tree is clear for this landing"
		return
	}
	m.problem = problemFromPreflight(m.problem.Action, preflight)
	m.cursor = 0
	m.note = "the same files still block the landing"
}

// problemFromPreflight rebuilds recovery details after a recheck.
func problemFromPreflight(action LandAction, preflight LandPreflight) *LandProblem {
	problem := &LandProblem{
		Action:       action,
		Summary:      "These files in the main checkout would be overwritten by the landing.",
		CanOverwrite: len(preflight.StaleChange) > 0,
		CanStash:     len(preflight.DirtyConflicts) > 0,
		Preflight:    &preflight,
	}
	for _, path := range preflight.StaleChange {
		problem.Files = append(problem.Files, LandFile{
			Path:   path,
			Reason: "edited in the main checkout after the run started",
		})
	}
	for _, path := range preflight.DirtyConflicts {
		problem.Files = append(problem.Files, LandFile{
			Path:   path,
			Reason: "local edits overlap with the branch",
		})
	}
	return problem
}

// groupingLabel is the user-facing name of a commit grouping.
func groupingLabel(grouping string) string {
	switch grouping {
	case "phase":
		return "per phase"
	case "squash":
		return "squash"
	default:
		return "per task"
	}
}

// nextGrouping cycles task -> phase -> squash -> task.
func nextGrouping(grouping string) string {
	switch grouping {
	case "task":
		return "phase"
	case "phase":
		return "squash"
	default:
		return "task"
	}
}
