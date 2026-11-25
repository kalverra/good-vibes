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
	// LandSign replays the branch with signed commits.
	LandSign LandAction = "sign"
	// LandOpenPR pushes the branch and opens or updates a pull request.
	LandOpenPR LandAction = "open-pr"
	// landBack returns from the signing screen without signing.
	landBack LandAction = "back"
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
	// OpenPR pushes the branch and opens or updates its pull request.
	// Nil disables the Open PR option.
	OpenPR func() (LandPRResult, error)
	// PRLabel overrides the default Open PR option label in the ready view.
	PRLabel string
	// OpenBranchPR pushes the branch the merge landed on and opens or updates
	// its pull request. The screen stays open after a merge to offer it, so a
	// person can sign, merge, and open the PR in one sitting. Nil ends the
	// screen right after the merge.
	OpenBranchPR func() (LandPRResult, error)
	// BranchPRLabel overrides the default label of the post-merge PR option.
	BranchPRLabel string
	// Apply performs an action. A nil problem means the action finished; a
	// non-nil problem switches the screen to the recovery view.
	Apply func(LandAction) (*LandProblem, error)
	// Preselect puts the cursor on this action when the view offers it. A ship
	// recipe uses it to open at the step that blocked.
	Preselect LandAction
	// Recheck re-runs the preflight after a manual fix.
	Recheck func() (LandPreflight, error)
	Stdin   io.Reader
	Stdout  io.Writer
}

// LandPRResult reports the pull request opened or updated from the landing screen.
type LandPRResult struct {
	Number int
	URL    string
	Base   string
}

// LandResult is the action that finished the landing screen.
type LandResult struct {
	Action LandAction
	PR     *LandPRResult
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
	signed    bool
	signing   bool
	// landed is set after a merge while the screen offers the follow-up PR.
	landed   bool
	busy     bool
	finished bool
	result   *LandResult
	err      error
}

// signDoneMsg reports the result of the signing run.
type signDoneMsg struct {
	commits int
	err     error
}

// publishDoneMsg reports the result of opening or updating a pull request.
type publishDoneMsg struct {
	pr  LandPRResult
	err error
}

// publishCommand runs the OpenPR callback while tea.Exec holds the terminal,
// so git push or gh prompts can read the keyboard.
type publishCommand struct {
	open func() (LandPRResult, error)
	pr   LandPRResult
	err  error
}

// Run opens or updates the pull request and records the result for tea.Exec.
func (c *publishCommand) Run() error {
	c.pr, c.err = c.open()
	return nil
}

// SetStdin ignores the terminal: publishing writes through the CLI's own streams.
func (c *publishCommand) SetStdin(io.Reader) {}

// SetStdout ignores the terminal: publishing writes through the CLI's own streams.
func (c *publishCommand) SetStdout(io.Writer) {}

// SetStderr ignores the terminal: publishing writes through the CLI's own streams.
func (c *publishCommand) SetStderr(io.Writer) {}

// signCommand runs a signing callback while tea.Exec holds the terminal, so
// GPG and SSH passphrase prompts can read the keyboard.
type signCommand struct {
	sign    func() (int, error)
	commits int
	err     error
}

// Run signs and records the result for the exec callback.
func (c *signCommand) Run() error {
	c.commits, c.err = c.sign()
	return nil
}

// SetStdin ignores the terminal: signing writes through the CLI's own streams.
func (c *signCommand) SetStdin(io.Reader) {}

// SetStdout ignores the terminal: signing writes through the CLI's own streams.
func (c *signCommand) SetStdout(io.Writer) {}

// SetStderr ignores the terminal: signing writes through the CLI's own streams.
func (c *signCommand) SetStderr(io.Writer) {}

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
	model := &landModel{
		opts:      opts,
		preflight: preflight,
		problem:   opts.Problem,
		grouping:  grouping,
		commits:   opts.Commits,
		signed:    opts.Signed,
	}
	model.selectPreset()
	return model
}

// selectPreset puts the cursor on the action a ship recipe opened at.
func (m *landModel) selectPreset() {
	if m.opts.Preselect == "" {
		return
	}
	for i, option := range m.options() {
		if option.action == m.opts.Preselect {
			m.cursor = i
			return
		}
	}
}

func (m *landModel) Init() tea.Cmd { return nil }

func (m *landModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if done, ok := msg.(signDoneMsg); ok {
		m.finishSign(done)
		return m, nil
	}
	if done, ok := msg.(publishDoneMsg); ok {
		return m, m.finishPublish(done)
	}
	if key, ok := msg.(tea.KeyPressMsg); ok {
		return m, m.handleKey(key)
	}
	return m, nil
}

func (m *landModel) View() tea.View {
	var b strings.Builder
	switch {
	case m.signing:
		b.WriteString(m.signingView())
	case m.landed:
		b.WriteString(m.landedView())
	default:
		b.WriteString(m.readyView())
	}
	view := tea.NewView(b.String())
	view.AltScreen = true
	return view
}

// readyView renders the landing and recovery choices.
func (m *landModel) readyView() string {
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
		"  ·  %d commit(s)  ·  %s  ·  %s",
		m.commits,
		groupingLabel(m.grouping),
		m.signatureStatus(),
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
	return b.String()
}

// landedView renders the step after a merge: open the pull request, or finish.
func (m *landModel) landedView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Landed " + m.opts.Change))
	if m.opts.RunID != "" {
		b.WriteString(subtleStyle.Render("  run " + m.opts.RunID))
	}
	b.WriteString("\n")
	b.WriteString(okStyle.Render("✓ Merged " + m.opts.Branch + " into " + m.currentBranch()))
	b.WriteString("\n\n")
	if m.note != "" {
		b.WriteString(warnStyle.Render("⚠ " + m.note))
		b.WriteString("\n\n")
	}
	for i, option := range m.landedOptions() {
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
	hints := "↑/↓ move · enter choose"
	if m.busy {
		hints = "opening the pull request…"
	}
	b.WriteString(hintStyle.Render(hints))
	return b.String()
}

// currentBranch is the branch the merge landed on.
func (m *landModel) currentBranch() string {
	if m.preflight.CurrentBranch != "" {
		return m.preflight.CurrentBranch
	}
	return m.opts.Current
}

// landedOptions lists the choices after a merge.
func (m *landModel) landedOptions() []landOption {
	label := m.opts.BranchPRLabel
	if label == "" {
		label = "Open PR for " + m.currentBranch()
	}
	return []landOption{
		{action: LandOpenPR, label: label, keys: "o"},
		{action: LandKeep, label: "Done", keys: "d/esc"},
	}
}

// handleLandedKey moves the cursor and chooses a post-merge action.
func (m *landModel) handleLandedKey(key tea.KeyPressMsg) tea.Cmd {
	if m.busy {
		return nil
	}
	m.note = ""
	options := m.landedOptions()
	switch key.String() {
	case "up", "k":
		m.cursor = (m.cursor - 1 + len(options)) % len(options)
	case "down", "j":
		m.cursor = (m.cursor + 1) % len(options)
	case "enter":
		if options[m.cursor].action == LandOpenPR {
			return m.startPublish()
		}
		return m.finishLanded()
	case "o":
		return m.startPublish()
	case "d", "b", "esc", "q", "ctrl+c":
		return m.finishLanded()
	}
	return nil
}

// finishLanded ends the screen after a merge, keeping the merge result.
func (m *landModel) finishLanded() tea.Cmd {
	m.finished = true
	return tea.Quit
}

// signingView renders the request to sign every commit on the branch.
func (m *landModel) signingView() string {
	var b strings.Builder
	b.WriteString(titleStyle.Render("Sign " + m.opts.Change))
	if m.opts.RunID != "" {
		b.WriteString(subtleStyle.Render("  run " + m.opts.RunID))
	}
	b.WriteString("\n")
	b.WriteString(labelStyle.Render("Branch  ") + valueStyle.Render(m.opts.Branch))
	b.WriteString("\n\n")
	b.WriteString(subtleStyle.Render(fmt.Sprintf(
		"Rewrite %d commit(s) %s with your git signing key.",
		m.commits,
		groupingLabel(m.grouping),
	)))
	b.WriteString("\n\n")
	if m.note != "" {
		b.WriteString(warnStyle.Render("⚠ " + m.note))
		b.WriteString("\n\n")
	}
	options := m.signOptions()
	for i, option := range options {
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
	hints := "↑/↓ move · enter choose · b/esc back"
	if m.busy {
		hints = "signing…"
	}
	b.WriteString(hintStyle.Render(hints))
	return b.String()
}

// signatureStatus is the header's report of the branch's signatures.
func (m *landModel) signatureStatus() string {
	if m.signed {
		return "signed"
	}
	return "unsigned"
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
	if m.offers(LandSign) {
		hints += " · s sign commits"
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
	// The options follow the usual flow: sign, merge, then open the PR.
	options := make([]landOption, 0, 5)
	if m.canSign() {
		options = append(options, landOption{
			action: LandSign,
			label:  "Sign every commit",
			keys:   "s",
		})
	}
	options = append(options,
		landOption{action: LandMerge, label: "Merge into " + m.preflight.CurrentBranch, keys: "m"},
		landOption{action: LandSwitch, label: "Switch to branch " + m.opts.Branch, keys: "c"},
	)
	if m.canOpenPR() {
		label := m.opts.PRLabel
		if label == "" {
			label = "Open PR"
		}
		options = append(options, landOption{
			action: LandOpenPR,
			label:  label,
			keys:   "o",
		})
	}
	return append(options, landOption{
		action: LandKeep,
		label:  "Keep on branch " + m.opts.Branch + " without switching",
		keys:   "b/esc",
	})
}

// signOptions lists the choices on the signing screen.
func (m *landModel) signOptions() []landOption {
	return []landOption{
		{action: LandSign, label: "Sign every commit", keys: "enter/s"},
		{action: landBack, label: "Back to the landing screen", keys: "b/esc"},
	}
}

// canSign reports whether the ready view may offer signing. A branch that is
// already signed has nothing to gain, and the recovery view keeps s for the
// stash action.
func (m *landModel) canSign() bool {
	return m.opts.Sign != nil && !m.signed && m.problem == nil
}

// canOpenPR reports whether the ready view may offer opening a pull request.
// The recovery view keeps o for overwriting stale change files.
func (m *landModel) canOpenPR() bool {
	if m.landed {
		return m.opts.OpenBranchPR != nil
	}
	return m.opts.OpenPR != nil && m.problem == nil
}

// handleKey moves the cursor and chooses an action.
func (m *landModel) handleKey(key tea.KeyPressMsg) tea.Cmd {
	if m.signing {
		return m.handleSignKey(key)
	}
	if m.landed {
		return m.handleLandedKey(key)
	}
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
		if m.offers(LandOpenPR) {
			return m.choose(LandOpenPR)
		}
		return m.choose(LandOverwrite)
	case "s":
		if m.offers(LandSign) {
			return m.choose(LandSign)
		}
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

// handleSignKey moves the signing screen's cursor and confirms or backs out.
func (m *landModel) handleSignKey(key tea.KeyPressMsg) tea.Cmd {
	switch key.String() {
	case "up", "k":
		m.moveSignCursor(-1)
	case "down", "j":
		m.moveSignCursor(1)
	case "enter":
		return m.chooseSignCurrent()
	case "s":
		return m.confirmSign()
	case "b", "esc":
		m.backToLanding()
	case "q", "ctrl+c":
		return m.keep()
	}
	return nil
}

// moveSignCursor moves the signing selection, wrapping at the ends.
func (m *landModel) moveSignCursor(delta int) {
	options := m.signOptions()
	m.cursor = (m.cursor + delta + len(options)) % len(options)
}

// chooseSignCurrent runs the highlighted signing option.
func (m *landModel) chooseSignCurrent() tea.Cmd {
	if m.cursor >= len(m.signOptions()) || m.signOptions()[m.cursor].action == landBack {
		m.backToLanding()
		return nil
	}
	return m.confirmSign()
}

// backToLanding returns to the ready view without signing.
func (m *landModel) backToLanding() {
	m.signing = false
	m.busy = false
	m.note = ""
	m.cursor = 0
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
	if action == LandSign {
		return m.startSigning()
	}
	if action == LandOpenPR {
		return m.startPublish()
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
	if action == LandMerge && m.opts.OpenBranchPR != nil {
		// The merge is done. Stay open for the follow-up pull request.
		m.landed = true
		m.cursor = 0
		m.note = ""
		return nil
	}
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

// startSigning opens the signing screen when the ready view offers it.
func (m *landModel) startSigning() tea.Cmd {
	if !m.canSign() {
		return nil
	}
	m.signing = true
	m.busy = false
	m.note = ""
	m.cursor = 0
	return nil
}

// confirmSign releases the terminal and signs the branch.
func (m *landModel) confirmSign() tea.Cmd {
	if !m.canSign() {
		return nil
	}
	m.busy = true
	m.note = ""
	command := m.signRequest()
	return tea.Exec(command, func(err error) tea.Msg {
		return signDoneMsg{commits: command.commits, err: errors.Join(err, command.err)}
	})
}

// signRequest captures the callback and grouping the signing run uses.
func (m *landModel) signRequest() *signCommand {
	sign, grouping := m.opts.Sign, m.grouping
	return &signCommand{sign: func() (int, error) {
		return sign(grouping)
	}}
}

// finishSign returns to the ready view after signing, or keeps the error on
// the signing screen so the person can retry or go back.
func (m *landModel) finishSign(msg signDoneMsg) {
	m.busy = false
	if msg.err != nil {
		m.note = msg.err.Error()
		return
	}
	m.signed = true
	m.commits = msg.commits
	m.signing = false
	m.cursor = 0
	m.note = fmt.Sprintf("signed %d commit(s) %s", msg.commits, groupingLabel(m.grouping))
}

// startPublish releases the terminal and runs OpenPR.
func (m *landModel) startPublish() tea.Cmd {
	if !m.canOpenPR() {
		return nil
	}
	m.busy = true
	m.note = ""
	command := m.publishRequest()
	return tea.Exec(command, func(err error) tea.Msg {
		return publishDoneMsg{pr: command.pr, err: errors.Join(err, command.err)}
	})
}

// publishRequest captures the OpenPR callback for tea.Exec.
func (m *landModel) publishRequest() *publishCommand {
	open := m.opts.OpenPR
	if m.landed {
		open = m.opts.OpenBranchPR
	}
	return &publishCommand{open: open}
}

// finishPublish exits the landing screen on success, or returns to the ready
// view with the error in m.note so the person can retry or keep the branch.
func (m *landModel) finishPublish(msg publishDoneMsg) tea.Cmd {
	m.busy = false
	if msg.err != nil {
		m.note = msg.err.Error()
		return nil
	}
	pr := msg.pr
	if m.landed {
		// The merge stays the landing's action; the PR rides along.
		m.result = &LandResult{Action: LandMerge, PR: &pr}
	} else {
		m.result = &LandResult{Action: LandOpenPR, PR: &pr}
	}
	m.finished = true
	return tea.Quit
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
