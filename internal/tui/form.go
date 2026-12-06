package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/quality"
)

// formOptions configures one agent picker.
type formOptions struct {
	catalog    Catalog
	initial    orchestrate.Roles
	change     string
	mode       string
	phaseLabel string
	maxRounds  int
	allowKeep  bool
	// gate makes the form edit the final gate's lineup instead of a phase's.
	gate bool
	// finalVerify reports whether the gate has verify commands, so an empty
	// reviewer list can warn that nothing will run.
	finalVerify bool
	// brief and start turn the picker into the start screen. Both are nil for
	// the per-phase picker.
	brief *implement.Brief
	start *orchestrate.StartPlan
	// profile is the selected profile for a boundary picker.
	profile string
	// profileName is the run's chosen profile, even when the choice's label
	// names a pair instead of the profile.
	profileName string
	// profileSource names where the selected profile came from, for the header.
	profileSource string
	resume        *ResumeInfo
	// plan is the resume plan the form edits. Nil for a new run.
	plan *orchestrate.ResumePlan
}

// catalogMsg carries the result of background discovery. A failed refresh
// keeps the current catalog and shows a quiet hint.
type catalogMsg struct {
	catalog Catalog
	err     error
}

// formFocus is the pane that owns the keyboard.
type formFocus int

const (
	focusPhases formFocus = iota
	focusAgents
	focusHeader
)

// assignmentScope is which part of the run the agents pane edits: every phase,
// one selected phase, or the final gate. It is one state so the form cannot
// show a mix such as final editing plus a selected phase.
type assignmentScope int

const (
	// scopePhase edits the selected phase's lineup.
	scopePhase assignmentScope = iota
	// scopeRun edits a run-wide buffer that applies to every phase.
	scopeRun
	// scopeFinal edits the final gate's lineup.
	scopeFinal
)

// roleForm is the agent picker. It edits a worker and a list of reviewers.
type roleForm struct {
	opts   formOptions
	draft  *orchestrate.Draft
	roles  orchestrate.Roles
	cursor int
	editor *roleEditor
	style  int
	teams  int
	focus  formFocus

	// planning is true when the form edits a lineup per phase.
	planning     bool
	phases       []change.Phase
	roster       []orchestrate.PhaseLineup
	phase        int
	resultRoster []orchestrate.PhaseLineup

	// scope is the active assignment. runRoles is the run-edit buffer shown in
	// run scope; it is a projection, never a second saved roster. The mixed
	// flags mark a run buffer whose saved phases do not share one value; they
	// are display state and never unify the roster.
	scope             assignmentScope
	runRoles          orchestrate.Roles
	runWorkerMixed    bool
	runReviewersMixed bool

	// final is the final gate row when the gate is on. finalRoles is its
	// editable lineup; roles stays the current phase's lineup.
	final       *orchestrate.FinalLineup
	finalRoles  orchestrate.Roles
	resultFinal *orchestrate.FinalLineup
	resultPair  *orchestrate.PairRecord

	width, height int
	// customizer reports that the start screen is showing the Phase
	// Customizer table instead of the Launchpad.
	customizer bool
	// footerLines is the wrapped height of startHints for the current view.
	footerLines   int
	finished      bool
	canceled      bool
	result        *orchestrate.Roles
	resultPlan    *orchestrate.ResumePlan
	errMsg        string
	discoveryNote string
}

// newRoleForm builds a picker from the current lineup.
func newRoleForm(opts formOptions) *roleForm {
	var choices []orchestrate.StartChoice
	if opts.start != nil {
		choices = opts.start.Choices
	}
	style := 0
	if len(choices) > 0 {
		style = opts.start.Initial
		if style < 0 || style >= len(choices) {
			style = 0
		}
	}
	if opts.plan != nil {
		var phases []change.Phase
		if opts.brief != nil {
			phases = opts.brief.Phases
		}
		d := orchestrate.ResumeDraft(*opts.plan, phases)
		form := &roleForm{
			opts:   opts,
			draft:  &d,
			style:  style,
			phases: append([]change.Phase(nil), phases...),
		}
		form.syncFromDraft()
		if form.planning && opts.brief != nil {
			form.phase = form.phaseIndex(opts.brief.Phase.Number)
		}
		form.roles = d.Lineup(form.currentPhase().Number)
		form.initScope()
		form.normalizeFocus()
		return form
	}

	if len(choices) > 0 && opts.resume == nil {
		var phases []change.Phase
		if opts.brief != nil {
			phases = opts.brief.Phases
		}
		d := orchestrate.NewDraft(choices[style], phases)
		form := &roleForm{
			opts:   opts,
			draft:  &d,
			style:  style,
			phases: append([]change.Phase(nil), phases...),
		}
		form.syncFromDraft()
		if form.planning && opts.brief != nil {
			form.phase = form.phaseIndex(opts.brief.Phase.Number)
		}
		form.roles = d.Lineup(form.currentPhase().Number)
		form.syncNormalizedRoles()
		form.initScope()
		form.normalizeFocus()
		if form.draft.Pair() != nil {
			// A pair is a whole-run choice, so the header opens focused and
			// shows what enter will start.
			form.focus = focusHeader
		}
		return form
	}

	if len(choices) > 0 && opts.initial.Worker.Harness == "" {
		opts.initial = choices[style].Roles
	}
	roles := opts.initial
	if len(choices) == 0 || roles.MaxRounds < 1 {
		roles.MaxRounds = opts.maxRounds
	}
	if roles.MaxRounds < 1 && len(choices) > 0 {
		roles.MaxRounds = choices[style].Roles.MaxRounds
	}
	roles.Reviewers = append([]orchestrate.Role(nil), opts.initial.Reviewers...)
	if opts.resume == nil {
		roles = normalizeRoles(roles, opts.catalog)
	}
	form := &roleForm{opts: opts, roles: roles, style: style}
	form.initScope()
	form.normalizeFocus()
	return form
}

func (f *roleForm) startChoices() []orchestrate.StartChoice {
	if f.opts.start == nil {
		return nil
	}
	return f.opts.start.Choices
}

func (f *roleForm) syncFromDraft() {
	if f.draft == nil {
		return
	}
	f.planning = f.draft.Planning()
	f.roster = f.draft.Roster()
	f.final = f.draft.Final()
	f.teams = f.draft.Teams()
	if err := f.draft.Err(); err != nil {
		f.errMsg = err.Error()
	}
	f.syncFinalRoles()
}

// focusOrder lists the panes this form can show, in Tab order. The agent
// controls come first so Tab from the initial run assignment reaches the phase
// list, then the header.
func (f *roleForm) focusOrder() []formFocus {
	order := []formFocus{focusAgents}
	if f.hasMasterPane() {
		order = append(order, focusPhases)
	}
	if len(f.startChoices()) > 0 {
		order = append(order, focusHeader)
	}
	return order
}

// normalizeFocus moves focus to the first available pane when the current one
// disappears, such as when a style switch drops the phase plan.
func (f *roleForm) normalizeFocus() {
	order := f.focusOrder()
	if slices.Contains(order, f.focus) {
		return
	}
	if len(order) > 0 {
		f.focus = order[0]
	}
}

// cycleFocus moves the pane focus in Tab order.
func (f *roleForm) cycleFocus(delta int) {
	order := f.focusOrder()
	if len(order) < 2 {
		return
	}
	index := 0
	for i, focus := range order {
		if focus == f.focus {
			index = i
			break
		}
	}
	f.focus = order[(index+delta+len(order))%len(order)]
	f.errMsg = ""
}

// initScope picks the assignment the screen opens on. A multi-phase plan opens
// on the run with the agent controls focused, so the common case needs no
// navigation. A one-phase orchestrated run focuses the same controls without a
// redundant All phases row.
func (f *roleForm) initScope() {
	if f.opts.resume != nil && f.opts.resume.Stage == StageFinalGate && f.final != nil {
		f.scope = scopeFinal
		f.focus = focusAgents
		return
	}
	if f.hasRunRow() {
		f.scope = scopeRun
		f.loadRun()
		f.focus = focusAgents
		return
	}
	f.scope = scopePhase
	if len(f.startChoices()) > 0 && !f.single() {
		f.focus = focusAgents
	}
}

// normalizeScope keeps the active assignment valid after a style or roster
// change. A vanished run plan falls back to one phase, and a removed final gate
// returns to the run or phase.
func (f *roleForm) normalizeScope() {
	if f.scope == scopeRun && !f.hasRunRow() {
		f.scope = scopePhase
	}
	if f.scope == scopeFinal && f.final == nil {
		if f.hasRunRow() {
			f.scope = scopeRun
		} else {
			f.scope = scopePhase
		}
	}
	if f.scope == scopeRun {
		f.loadRun()
		return
	}
	f.runWorkerMixed = false
	f.runReviewersMixed = false
}

// currentMaxRounds is the round budget the current lineup carries. A boundary
// picker has no styles, so the run's budget wins over any saved lineup budget.
func (f *roleForm) currentMaxRounds() int {
	if f.draft != nil {
		return f.draft.MaxRounds()
	}
	choices := f.startChoices()
	maxRounds := f.roles.MaxRounds
	if len(choices) == 0 || maxRounds < 1 {
		maxRounds = f.opts.maxRounds
	}
	if maxRounds < 1 && len(choices) > 0 {
		if style, ok := f.selectedStyle(); ok {
			maxRounds = style.Roles.MaxRounds
		}
	}
	return maxRounds
}

// loadRun snapshots a lineup for the run scope. It reads the first available
// phase so a mixed roster is not silently unified; the snapshot is a display
// and editing aid, not the saved plan.
func (f *roleForm) loadRun() {
	maxRounds := f.currentMaxRounds()
	roles := f.roles
	if f.planning {
		if lineup, ok := f.firstRunLineup(); ok {
			roles = lineup.Roles(maxRounds)
		}
	}
	roles.Reviewers = append([]orchestrate.Role(nil), roles.Reviewers...)
	if roles.Cadence == "" {
		roles.Cadence = f.defaultCadence()
	}
	roles.MaxRounds = maxRounds
	f.runRoles = roles
	f.refreshRunMixed()
}

// refreshRunMixed marks a run buffer whose phases do not share one worker or
// reviewer list. It reads the saved roster and never writes it.
func (f *roleForm) refreshRunMixed() {
	f.runWorkerMixed, f.runReviewersMixed = false, false
	if !f.planning || len(f.phases) < 2 {
		return
	}
	base, found := f.firstRunLineup()
	if !found {
		return
	}
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if !ok {
			continue
		}
		if lineup.Worker != base.Worker {
			f.runWorkerMixed = true
		}
		if !slices.Equal(lineup.Reviewers, base.Reviewers) {
			f.runReviewersMixed = true
		}
	}
}

// firstRunLineup is the first saved phase lineup, the baseline a run-scope
// editor starts from.
func (f *roleForm) firstRunLineup() (orchestrate.PhaseLineup, bool) {
	for _, phase := range f.phases {
		if lineup, ok := orchestrate.FindLineup(f.roster, phase.Number); ok {
			return lineup, true
		}
	}
	return orchestrate.PhaseLineup{}, false
}

// defaultCadence is the selected style's default review cadence.
func (f *roleForm) defaultCadence() string {
	choices := f.startChoices()
	if f.style >= 0 && f.style < len(choices) {
		if c := choices[f.style].Roles.Cadence; c != "" {
			return c
		}
	}
	return config.CadenceChange
}

// cadence is the selected phase's effective review cadence.
func (f *roleForm) cadence() string {
	if c := f.roles.Cadence; c != "" {
		return c
	}
	return f.defaultCadence()
}

// hasFinalReviewers reports whether the final gate will run a reviewer.
func (f *roleForm) hasFinalReviewers() bool {
	return f.final != nil && len(f.final.Reviewers) > 0
}

// activeRoster is the roster the review line sees: the edited phase lineups,
// or the current lineup when the form has no phase plan.
func (f *roleForm) activeRoster() []orchestrate.PhaseLineup {
	if f.planning {
		return f.roster
	}
	return []orchestrate.PhaseLineup{f.roles.ForPhase(1, "")}
}

// cycleCadence moves the selected phase through change, phase, and task. The
// final gate has no cadence, so its form ignores the key. A boundary picker has
// no phase pane to press it in, so its agents pane owns the key instead.
func (f *roleForm) cycleCadence() {
	if f.scope != scopePhase || f.opts.gate {
		return
	}
	switch f.cadence() {
	case config.CadenceChange:
		f.roles.Cadence = config.CadencePhase
	case config.CadencePhase:
		f.roles.Cadence = config.CadenceTask
	default:
		f.roles.Cadence = config.CadenceChange
	}
	f.errMsg = ""
	if f.draft != nil {
		f.savePhaseEdit()
	}
	if f.reviewersHidden() && f.cursor > 0 {
		// The saved reviewers leave the cursor's path until the cadence
		// brings them back.
		f.cursor = 0
	}
}

// boundary reports whether the form edits one lineup at a phase boundary. It
// has no run plan and no styles, so it also has no master pane.
func (f *roleForm) boundary() bool {
	return len(f.startChoices()) == 0
}

// hasRunRow reports whether the All phases row adds information. A one-phase
// plan is its own run, so it keeps the phase row and skips the redundant scope
// row.
func (f *roleForm) hasRunRow() bool {
	return f.planning && len(f.phases) > 1
}

// reviewersHidden reports whether the edited phase's reviewers never run where
// the phase does. A change-cadence phase defers its review to the final gate,
// so the detail pane and the agent keys skip its saved reviewers. The final
// gate's own form always shows them.
func (f *roleForm) reviewersHidden() bool {
	if f.opts.gate || f.scope != scopePhase || f.single() {
		return false
	}
	return f.cadence() == config.CadenceChange
}

// syncFinalRoles copies the final lineup into the editor's roles.
func (f *roleForm) syncFinalRoles() {
	if f.final == nil {
		f.finalRoles = orchestrate.Roles{}
		return
	}
	maxRounds := f.final.MaxRounds
	if maxRounds < 1 {
		maxRounds = f.currentMaxRounds()
	}
	f.final.MaxRounds = maxRounds
	f.finalRoles = orchestrate.Roles{
		Worker:    f.final.Worker,
		Reviewers: append([]orchestrate.Role(nil), f.final.Reviewers...),
		MaxRounds: maxRounds,
	}
}

// editingRoles is the lineup the worker and reviewer editor changes.
func (f *roleForm) editingRoles() *orchestrate.Roles {
	switch f.scope {
	case scopeFinal:
		return &f.finalRoles
	case scopeRun:
		return &f.runRoles
	default:
		return &f.roles
	}
}

// teamLimit is the widest parallel group still ahead. Zero means the brief has
// no group, so the team count has nothing to cap.
func (f *roleForm) teamLimit() int {
	if f.draft == nil {
		return 0
	}
	return f.draft.TeamLimit()
}

// hasTeams reports whether a phase in a parallel group is still ahead.
func (f *roleForm) hasTeams() bool {
	return f.teamLimit() > 0
}

// showTeams reports whether the team count can be changed. It needs an
// orchestrated start or resume and a phase in a parallel group.
func (f *roleForm) showTeams() bool {
	return len(f.startChoices()) > 0 && !f.single() && f.hasTeams()
}

// changeTeams raises or lowers the team count without leaving its range.
func (f *roleForm) changeTeams(delta int) {
	if !f.showTeams() {
		if f.hasTeams() && len(f.startChoices()) > 0 {
			f.errMsg = "teams need an orchestrated run; press → to choose one"
		}
		return
	}
	if f.draft != nil {
		f.draft.SetTeams(f.draft.Teams() + delta)
		f.teams = f.draft.Teams()
		f.errMsg = ""
	}
}

// selectionTeams is the count a finished screen returns to the run.
func (f *roleForm) selectionTeams() int {
	if len(f.startChoices()) == 0 || f.single() {
		return 0
	}
	return f.teams
}

// normalizeRoles replaces roles the catalog cannot offer with defaults.
func normalizeRoles(roles orchestrate.Roles, catalog Catalog) orchestrate.Roles {
	if !roleInCatalog(roles.Worker, catalog) {
		roles.Worker = orchestrate.Role{Harness: catalog.First().Name}
	}
	for i, reviewer := range roles.Reviewers {
		if !roleInCatalog(reviewer, catalog) {
			roles.Reviewers[i] = catalog.DefaultReviewer(roles.Worker)
		}
	}
	return roles
}

// styleName is the selected run style, or the mode for a phase picker.
func (f *roleForm) styleName() string {
	choices := f.startChoices()
	if len(choices) == 0 {
		return f.opts.mode
	}
	return choices[f.style].Style
}

// styleProfile is the selected profile, or empty for the current config.
func (f *roleForm) styleProfile() string {
	choices := f.startChoices()
	if len(choices) == 0 {
		return ""
	}
	return choices[f.style].Profile
}

// styleLabel is the selected style's menu text.
func (f *roleForm) styleLabel() string {
	choices := f.startChoices()
	if len(choices) == 0 {
		return f.opts.mode
	}
	style := choices[f.style]
	if style.Label != "" {
		return style.Label
	}
	return style.Profile
}

// single reports whether the picker is choosing one interactive session.
func (f *roleForm) single() bool {
	return len(f.startChoices()) > 0 && f.styleName() == StyleSingle
}

// selectedStyle returns the style the form is editing.
func (f *roleForm) selectedStyle() (orchestrate.StartChoice, bool) {
	choices := f.startChoices()
	if f.style < 0 || f.style >= len(choices) {
		return orchestrate.StartChoice{}, false
	}
	return choices[f.style], true
}

// phaseIndex finds a phase by number.
func (f *roleForm) phaseIndex(number int) int {
	for i, phase := range f.phases {
		if phase.Number == number {
			return i
		}
	}
	return 0
}

// currentPhase is the phase whose tasks and lineup the form shows.
func (f *roleForm) currentPhase() change.Phase {
	if f.planning && f.phase >= 0 && f.phase < len(f.phases) {
		return f.phases[f.phase]
	}
	if f.opts.brief != nil {
		return f.opts.brief.Phase
	}
	return change.Phase{}
}

// savePhaseEdit writes the selected phase and clears the profile that
// prefilled it.
func (f *roleForm) savePhaseEdit() {
	if f.draft == nil {
		return
	}
	if f.planning {
		if f.phase < 0 || f.phase >= len(f.phases) {
			return
		}
		phase := f.phases[f.phase]
		f.draft.SetPhase(f.roles.ForPhase(phase.Number, phase.Name))
	} else {
		f.draft.SetPhase(f.roles.ForPhase(1, ""))
	}
	f.syncFromDraft()
}

// loadPhase loads the selected phase's lineup into the editor.
func (f *roleForm) loadPhase() {
	if f.draft == nil || !f.planning || f.phase < 0 || f.phase >= len(f.phases) {
		return
	}
	f.roles = f.draft.Lineup(f.phases[f.phase].Number)
}

// saveCurrent persists whichever lineup the editor is changing when leaving a
// row. Phase and run rows only persist on explicit edits.
func (f *roleForm) saveCurrent() {
	if f.scope == scopeFinal {
		f.saveFinal()
	}
}

// saveCurrentEdit is saveCurrent for a person's change. It clears the profile
// that prefilled the row. A run-wide edit replaces every phase's worker and
// reviewers, keeps each phase's cadence, and replans an inherited final gate.
func (f *roleForm) saveCurrentEdit() {
	switch f.scope {
	case scopeFinal:
		f.saveFinal()
	case scopeRun:
		f.applyRunEdit()
	default:
		f.savePhaseEdit()
	}
}

// applyRunEdit copies the run-edit buffer's agents to every phase.
func (f *roleForm) applyRunEdit() {
	if f.draft == nil || !f.planning {
		return
	}
	f.draft.SetAll(f.runRoles)
	f.syncFromDraft()
	f.refreshRunMixed()
	f.loadPhase()
}

// saveFinal writes the edited final lineup back to its row.
func (f *roleForm) saveFinal() {
	if f.draft == nil {
		return
	}
	f.draft.SetFinal(f.finalRoles.Worker, f.finalRoles.Reviewers, false)
	f.syncFromDraft()
}

// markFinalReviewersEdited records that a person set the final reviewers, so
// they no longer count as the run's fallback.
func (f *roleForm) markFinalReviewersEdited() {
	if f.draft != nil && f.scope == scopeFinal && f.final != nil {
		f.draft.SetFinal(f.finalRoles.Worker, f.finalRoles.Reviewers, true)
		f.syncFromDraft()
	}
}

// rowOffset is the number of rows before the first phase: the All phases row
// when it is shown.
func (f *roleForm) rowOffset() int {
	if f.hasRunRow() {
		return 1
	}
	return 0
}

// rowCount is the All phases row, the phase rows, and the final gate row.
// Without a phase plan, the current lineup is still one implicit row that tab
// can leave.
func (f *roleForm) rowCount() int {
	count := 0
	if f.planning {
		count = len(f.phases) + f.rowOffset()
	}
	if f.final != nil {
		if !f.planning {
			count++
		}
		count++
	}
	return max(count, 1)
}

// rowIndex is the focused roster row.
func (f *roleForm) rowIndex() int {
	switch f.scope {
	case scopeFinal:
		return f.rowCount() - 1
	case scopeRun:
		if f.hasRunRow() {
			return 0
		}
	}
	if f.planning {
		return f.phase + f.rowOffset()
	}
	return 0
}

// selectRow moves the roster selection to one row and loads its scope.
func (f *roleForm) selectRow(target int) {
	count := f.rowCount()
	if target < 0 || target >= count {
		return
	}
	if f.hasRunRow() && target == 0 {
		f.scope = scopeRun
		f.loadRun()
		return
	}
	if f.final != nil && target == count-1 {
		f.scope = scopeFinal
		f.syncFinalRoles()
		return
	}
	index := target - f.rowOffset()
	if index < 0 || index >= len(f.phases) {
		f.scope = scopePhase
		return
	}
	f.scope = scopePhase
	f.phase = index
	f.loadPhase()
}

// changePhase moves the roster cursor to the next phase or the final gate.
func (f *roleForm) changePhase(delta int) {
	count := f.rowCount()
	if count < 2 {
		return
	}
	f.saveCurrent()
	target := (f.rowIndex() + delta + count) % count
	f.selectRow(target)
	f.cursor = 0
	f.errMsg = ""
}

// applyToAll copies the selected phase's lineup to every phase. It is a phase
// shortcut: run scope already applies edits everywhere, and it never copies
// into the final gate row.
func (f *roleForm) applyToAll() {
	if f.draft == nil || !f.planning || f.scope != scopePhase {
		return
	}
	for _, phase := range f.phases {
		f.draft.SetPhase(f.roles.ForPhase(phase.Number, phase.Name))
	}
	f.syncFromDraft()
	f.errMsg = ""
}

// changeStyle moves the run-style cursor and reloads that style's lineup.
func (f *roleForm) changeStyle(delta int) {
	choices := f.startChoices()
	count := len(choices)
	if count <= 1 || f.draft == nil {
		return
	}
	f.style = (f.style + delta + count) % count
	var phases []change.Phase
	if f.opts.brief != nil {
		phases = f.opts.brief.Phases
	}
	d := orchestrate.NewDraft(choices[f.style], phases)
	f.draft = &d
	f.phases = append([]change.Phase(nil), phases...)
	f.syncFromDraft()
	f.roles = f.draft.Lineup(f.currentPhase().Number)
	f.normalizeScope()
	f.cursor = 0
	f.errMsg = ""
	f.normalizeFocus()
}

// itemCount is the worker, its reviewers, and the add row. A change-cadence
// phase hides its reviewers, so only the worker is reachable.
func (f *roleForm) itemCount() int {
	if f.single() || f.reviewersHidden() {
		return 1
	}
	return len(f.editingRoles().Reviewers) + 2
}

// addIndex is the position of the add-reviewer row, or -1 when the form has no
// reviewer list to add to.
func (f *roleForm) addIndex() int {
	if f.single() || f.reviewersHidden() {
		return -1
	}
	return len(f.editingRoles().Reviewers) + 1
}

// Update handles one message. It returns a command for the text input when the
// custom model field is focused.
func (f *roleForm) Update(msg tea.Msg) tea.Cmd {
	if catalog, ok := msg.(catalogMsg); ok {
		f.applyCatalog(catalog)
		return nil
	}
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		f.width = size.Width
		f.height = size.Height
		if f.editor != nil {
			f.editor.setSize(size.Width, size.Height)
		}
		return nil
	}
	if f.editor != nil {
		cmd := f.editor.Update(msg)
		if f.editor.done {
			if !f.editor.canceled {
				f.setRole(f.editor.target, f.editor.role)
			}
			f.editor = nil
		}
		return cmd
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	return f.handleKey(key)
}

// applyCatalog swaps in a refreshed catalog. An empty or failed result keeps
// the current list and shows a quiet hint.
func (f *roleForm) applyCatalog(msg catalogMsg) {
	if msg.err != nil || len(msg.catalog.Harnesses) == 0 {
		f.discoveryNote = "discovery unavailable · using config"
		return
	}
	f.opts.catalog = msg.catalog
	f.discoveryNote = ""
	if f.editor != nil {
		f.editor.replaceCatalog(msg.catalog)
	}
	if f.opts.plan == nil {
		f.syncNormalizedRoles()
		if f.final != nil {
			f.finalRoles = normalizeRoles(f.finalRoles, f.opts.catalog)
			f.saveFinal()
		}
	}
}

func (f *roleForm) syncNormalizedRoles() {
	norm := normalizeRoles(f.roles, f.opts.catalog)
	if norm.Equal(f.roles) && norm.Cadence == f.roles.Cadence {
		return
	}
	f.roles = norm
	if f.draft == nil {
		return
	}
	if f.planning {
		if f.phase < 0 || f.phase >= len(f.phases) {
			return
		}
		phase := f.phases[f.phase]
		f.draft.SyncPhase(norm.ForPhase(phase.Number, phase.Name))
	} else {
		f.draft.SyncPhase(norm.ForPhase(1, ""))
	}
	f.syncFromDraft()
}

// roleLines renders a role as a primary identity line and a muted telemetry
// line. The identity resolves a tier to its model; the telemetry carries the
// provider, price, and quality score.
func (f *roleForm) roleLines(role orchestrate.Role) (identity, detail string) {
	model := f.opts.catalog.ModelFor(role)
	identity = styledRoleLabel(role, f.opts.catalog)
	if choice, ok := f.opts.catalog.Harness(role.Harness); ok && choice.Missing() {
		identity += " (not installed)"
	}
	var parts []string
	if provider := modelProvider(model); provider != "" {
		parts = append(parts, providerTag(provider))
	}
	if price, ok := f.opts.catalog.PriceFor(role); ok {
		parts = append(parts, subtleStyle.Render(price.Compact()))
	}
	if score, ok := f.opts.catalog.QualityFor(role); ok {
		if compact := score.Compact(); compact != "" {
			parts = append(parts, subtleStyle.Render(compact))
		}
	}
	return identity, strings.Join(parts, subtleStyle.Render(" · "))
}

// modelProvider is the provider prefix in a model id, such as "openai" in
// "openai/gpt-5". It is empty when the id has no provider path.
func modelProvider(model string) string {
	if i := strings.IndexByte(model, '/'); i > 0 {
		return model[:i]
	}
	return ""
}

// handleLaunchpadKey maps the start screen's single-key actions. Selection
// keys like up/down and tab are deliberately inert: the Launchpad has no rows
// to walk, and per-phase overrides live in the Phase Customizer.
func (f *roleForm) handleLaunchpadKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "left", "h":
		if f.opts.resume == nil {
			f.changeStyle(-1)
		}
	case "right", "l":
		if f.opts.resume == nil {
			f.changeStyle(1)
		}
	case "w":
		f.openLaunchpadEditor(0)
	case "r":
		if !f.single() {
			f.openLaunchpadEditor(1)
		}
	case "c":
		f.cycleRunCadence()
	case "t":
		f.changeTeams(1)
	case "+", "=", "shift+=", "equal", "plus":
		f.changeTeams(1)
	case "-", "shift+-", "minus":
		f.changeTeams(-1)
	case "a":
		if !f.single() && !f.reviewersHidden() {
			f.addReviewer()
		}
	case "d":
		if !f.single() && !f.reviewersHidden() {
			f.removeLastReviewer()
		}
	case "p":
		f.openCustomizer()
	case "enter", "s", "ctrl+s":
		f.submit()
	case "esc", "q", "ctrl+c":
		f.cancel()
	}
}

// handleKey moves the cursor, edits a role, or finishes the form.
func (f *roleForm) handleKey(key tea.KeyPressMsg) tea.Cmd {
	if f.launchpad() {
		if f.customizer {
			f.handleCustomizerKey(key)
			return nil
		}
		f.handleLaunchpadKey(key)
		return nil
	}
	switch key.String() {
	case "tab":
		f.cycleFocus(1)
	case "shift+tab":
		f.cycleFocus(-1)
	case "up", "k":
		f.moveCursor(-1)
	case "down", "j":
		f.moveCursor(1)
	case "left", "h":
		if f.focus == focusHeader {
			f.changeStyle(-1)
		}
	case "right", "l":
		if f.focus == focusHeader {
			f.changeStyle(1)
		}
	case "+", "=", "shift+=", "equal", "plus":
		if f.focus == focusHeader {
			f.changeTeams(1)
		}
	case "-", "shift+-", "minus":
		if f.focus == focusHeader {
			f.changeTeams(-1)
		}
	case "enter":
		f.enter()
	case "a":
		if f.canEditReviewers() {
			f.addReviewer()
		}
	case "A":
		if f.focus == focusPhases {
			f.applyToAll()
		}
	case "c":
		if f.canCycleCadence() {
			f.cycleCadence()
		}
	case "d":
		if f.canEditReviewers() {
			f.removeReviewer(f.cursor)
		}
	case "s", "ctrl+s":
		f.submit()
	case "q", "ctrl+c":
		f.cancel()
	case "esc":
		f.escape()
	}
	return nil
}

// canEditReviewers reports whether the focused agents pane can add, remove, or
// select reviewers. A change-cadence phase hides them.
func (f *roleForm) canEditReviewers() bool {
	return f.focus == focusAgents && !f.single() && !f.reviewersHidden()
}

// canCycleCadence reports whether the cadence key applies to the focused pane.
// Cadence belongs to one phase, so run and final scope do not offer it. A
// boundary picker has no phase pane and uses its agents pane instead.
func (f *roleForm) canCycleCadence() bool {
	if f.scope != scopePhase {
		return false
	}
	if f.focus == focusPhases {
		return true
	}
	return f.focus == focusAgents && f.boundary() && !f.opts.gate
}

// moveCursor moves the selection inside the focused pane.
func (f *roleForm) moveCursor(delta int) {
	switch f.focus {
	case focusPhases:
		f.changePhase(delta)
	case focusAgents:
		f.cursor = (f.cursor + delta + f.itemCount()) % f.itemCount()
		f.errMsg = ""
	}
}

// enter acts on the focused pane's selection. The header starts the run, so a
// pair that opens there needs only enter.
func (f *roleForm) enter() {
	switch f.focus {
	case focusHeader:
		f.submit()
	case focusPhases:
		f.focus = focusAgents
		f.errMsg = ""
	case focusAgents:
		index := f.cursor
		if f.reviewersHidden() || index > len(f.editingRoles().Reviewers) {
			// A hidden reviewer is not on the cursor's path.
			index = 0
		}
		if index == f.addIndex() {
			f.addReviewer()
			return
		}
		f.editRole(index)
	}
}

// escape backs out of the agents pane, or cancels the form when there is no
// pane to return to.
func (f *roleForm) escape() {
	if f.focus == focusAgents {
		switch {
		case f.hasMasterPane():
			f.focus = focusPhases
			f.errMsg = ""
			return
		case len(f.startChoices()) > 0:
			f.focus = focusHeader
			f.errMsg = ""
			return
		}
	}
	f.cancel()
}

// cancel dismisses the form without a selection.
func (f *roleForm) cancel() {
	f.canceled = true
	f.finished = true
	f.result = nil
}

// addReviewer appends a reviewer and selects it.
func (f *roleForm) addReviewer() {
	roles := f.editingRoles()
	reviewer := f.opts.catalog.DefaultReviewer(roles.Worker)
	roles.Reviewers = append(roles.Reviewers, reviewer)
	f.cursor = len(roles.Reviewers)
	f.markFinalReviewersEdited()
	f.errMsg = ""
	f.saveCurrentEdit()
}

// removeReviewer deletes a reviewer when the cursor is on one.
func (f *roleForm) removeReviewer(index int) {
	roles := f.editingRoles()
	if index < 1 || index > len(roles.Reviewers) {
		return
	}
	roles.Reviewers = append(roles.Reviewers[:index-1], roles.Reviewers[index:]...)
	if f.cursor > len(roles.Reviewers) {
		f.cursor = len(roles.Reviewers)
	}
	f.markFinalReviewersEdited()
	f.errMsg = ""
	f.saveCurrentEdit()
}

// editRole opens the harness and model editor for one slot.
func (f *roleForm) editRole(index int) {
	roles := f.editingRoles()
	role := roles.Worker
	if index > 0 {
		role = roles.Reviewers[index-1]
	}
	f.editor = newRoleEditor(f.opts.catalog, role, index, f.width)
	f.editor.targetLabel = f.modelPickerTitle(index)
	if f.scope == scopeRun && (f.runWorkerMixed || f.runReviewersMixed) {
		f.editor.warning = "This run uses different agents by phase. " +
			"Confirming applies this worker and reviewer list to every phase."
	}
}

// setRole writes an edited role back to its slot. A reviewer slot one past the
// list appends, so the Launchpad can create a reviewer that was not there.
func (f *roleForm) setRole(index int, role orchestrate.Role) {
	roles := f.editingRoles()
	switch {
	case index == 0:
		roles.Worker = role
	case index-1 < len(roles.Reviewers):
		roles.Reviewers[index-1] = role
		f.markFinalReviewersEdited()
	case index-1 == len(roles.Reviewers):
		roles.Reviewers = append(roles.Reviewers, role)
		f.markFinalReviewersEdited()
	}
	f.errMsg = ""
	f.saveCurrentEdit()
}

// submit validates and closes the form.
func (f *roleForm) submit() {
	if f.draft != nil {
		current := f.currentPhase().Number
		if f.opts.brief != nil && f.opts.brief.Phase.Number > 0 {
			current = f.opts.brief.Phase.Number
		}
		res, err := f.draft.Result(current)
		if err != nil {
			f.errMsg = err.Error()
			return
		}
		f.result = &res.Roles
		f.resultRoster = res.Roster
		f.resultFinal = res.Final
		f.resultPair = res.Pair
		f.teams = res.Teams
		f.resultPlan = res.Plan
		f.finished = true
		return
	}
	result := f.roles
	result.MaxRounds = f.currentMaxRounds()
	result.Reviewers = append([]orchestrate.Role(nil), result.Reviewers...)
	if err := result.Validate(); err != nil {
		f.errMsg = err.Error()
		return
	}
	f.result = &result
	f.finished = true
}

// View renders the picker or the start screen.
func (f *roleForm) View(width int) string {
	if width < 40 {
		width = 40
	}
	if f.editor != nil {
		return f.editor.View(width)
	}
	if len(f.startChoices()) > 0 {
		if f.customizer {
			return f.viewCustomizer(width)
		}
		return f.viewLaunchpad(width)
	}

	f.footerLines = 1
	var b strings.Builder
	if f.opts.resume != nil {
		f.renderResume(&b, width)
		b.WriteByte('\n')
	}
	b.WriteString(titleStyle.Render(f.paneTitle()))
	if f.opts.phaseLabel != "" {
		b.WriteString(subtleStyle.Render("  " + f.opts.phaseLabel))
	}
	b.WriteByte('\n')
	if f.opts.gate {
		b.WriteString(subtleStyle.Render("Reviews the whole change after the last phase."))
		b.WriteByte('\n')
	}
	b.WriteString(subtleStyle.Render(fmt.Sprintf(
		"%s · mode %s · max %d rounds",
		f.opts.change,
		f.opts.mode,
		f.opts.maxRounds,
	)))
	b.WriteString("\n\n")
	if f.opts.brief != nil {
		f.renderPlan(&b, width)
		b.WriteByte('\n')
	}
	if f.planning || f.final != nil {
		f.renderRoster(&b, width)
		b.WriteByte('\n')
	}
	f.renderAgentConfig(&b, width)

	if f.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(failStyle.Render("  " + f.errMsg))
		b.WriteByte('\n')
	}
	if f.discoveryNote != "" {
		b.WriteString("\n")
		b.WriteString(subtleStyle.Render("  " + f.discoveryNote))
		b.WriteByte('\n')
	}
	b.WriteString("\n")
	b.WriteString(hint("↑/↓", "move"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("enter", "edit"))
	if !f.single() && !f.reviewersHidden() {
		b.WriteString(hintStyle.Render("  ·  "))
		b.WriteString(hint("a", "add"))
		b.WriteString(hintStyle.Render("  ·  "))
		b.WriteString(hint("d", "remove"))
	}
	if f.boundary() && !f.opts.gate {
		b.WriteString(hintStyle.Render("  ·  "))
		b.WriteString(hint("c", "cadence"))
	}
	b.WriteString(hintStyle.Render("  ·  "))
	if f.opts.allowKeep {
		b.WriteString(hint("s", "keep these"))
		b.WriteString(hintStyle.Render("  ·  "))
		b.WriteString(hint("esc", "keep current"))
	} else {
		b.WriteString(hint("s", "start run"))
		b.WriteString(hintStyle.Render("  ·  "))
		b.WriteString(hint("esc", "cancel"))
	}
	b.WriteByte('\n')
	return b.String()
}

// launchpadMaxWidth keeps the start screen at a comfortable reading width on
// wide terminals. The phase table and model picker use their own caps.
const launchpadMaxWidth = 88

// launchpadLabelWidth is the aligned first column of the Launchpad controls.
const launchpadLabelWidth = 10

// launchpad reports whether the form is showing the start-screen Launchpad.
func (f *roleForm) launchpad() bool {
	return len(f.startChoices()) > 0
}

// viewLaunchpad renders the single-column start screen: a header, the run-wide
// controls, the next task, and the keys that act on them.
func (f *roleForm) viewLaunchpad(width int) string {
	content := contentWidth(width, launchpadMaxWidth)
	f.footerLines = 1

	var b strings.Builder
	b.WriteString(f.renderHeader(content))
	b.WriteString("\n\n")
	b.WriteString(f.renderLaunchpadControls(content))
	b.WriteByte('\n')
	if next := f.renderNextUp(content); next != "" {
		b.WriteString(next)
		b.WriteByte('\n')
	}
	if f.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(failStyle.Render("  " + f.errMsg))
		b.WriteByte('\n')
	}
	if f.discoveryNote != "" {
		b.WriteString("\n")
		b.WriteString(subtleStyle.Render("  " + f.discoveryNote))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(f.startHints(content))
	b.WriteByte('\n')
	return b.String()
}

// customizerMaxWidth keeps the phase table compact on wide terminals.
const customizerMaxWidth = 96

// customizerColumnWidths are the aligned widths of the phase table's cells.
type customizerColumnWidths struct {
	num    int
	phase  int
	risk   int
	build  int
	review int
}

// total is the full table width, including the cursor marker and cell gaps.
func (w customizerColumnWidths) total() int {
	const (
		markerWidth = 2
		columnGaps  = 4 * 2
	)
	return markerWidth + w.num + w.phase + w.risk + w.build + w.review + columnGaps
}

// customizerWidths splits the content width across the table columns. The
// phase and review cells share the room the fixed cells leave, and every cell
// keeps a readable minimum on narrow terminals.
func customizerWidths(total int) customizerColumnWidths {
	const (
		markerWidth = 2
		columnGaps  = 4 * 2
	)
	available := max(total-markerWidth-columnGaps, 30)
	num := 2
	risk := 4
	build := min(max(available/4, 8), 22)
	remaining := max(available-num-risk-build, 12)
	phase := max(remaining/2, 6)
	review := remaining - phase
	if review < 6 {
		review = 6
		phase = max(remaining-review, 4)
	}
	return customizerColumnWidths{num: num, phase: phase, risk: risk, build: build, review: review}
}

// canCustomize reports whether the start screen has phase rows to show in the
// Phase Customizer. A single session has neither phase rows nor a gate.
func (f *roleForm) canCustomize() bool {
	return len(f.startChoices()) > 0 && !f.single() && f.customizerRowCount() > 0
}

// openCustomizer switches the start screen to the phase table. It opens on the
// row the Launchpad was already showing.
func (f *roleForm) openCustomizer() {
	if !f.canCustomize() {
		return
	}
	index := f.customizerIndex()
	f.customizer = true
	f.errMsg = ""
	f.selectCustomizerRow(index)
}

// handleCustomizerKey maps the phase table's keys. The table edits one row at a
// time; select and return to the Launchpad for run-wide controls.
func (f *roleForm) handleCustomizerKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "up", "k", "shift+tab":
		f.moveCustomizer(-1)
	case "down", "j", "tab":
		f.moveCustomizer(1)
	case "w":
		f.openCustomizerEditor(0)
	case "r":
		f.openCustomizerEditor(1)
	case "c":
		if f.scope == scopePhase {
			f.cycleCadence()
		}
	case "x":
		f.resetCustomizerRow()
	case "enter", "s", "ctrl+s":
		f.submit()
	case "esc":
		f.customizer = false
		f.errMsg = ""
	case "q", "ctrl+c":
		f.cancel()
	}
}

// customizerPhases is the phase list the table shows. A one-phase start still
// gets its phase row even when the draft does not plan a lineup per phase.
func (f *roleForm) customizerPhases() []change.Phase {
	if f.planning {
		return f.phases
	}
	if f.opts.brief == nil {
		return nil
	}
	phase := f.opts.brief.Phase
	if phase.Number == 0 && phase.Name == "" {
		return nil
	}
	return []change.Phase{phase}
}

// customizerRowCount is the phase rows plus the final gate row.
func (f *roleForm) customizerRowCount() int {
	count := len(f.customizerPhases())
	if f.final != nil {
		count++
	}
	return count
}

// customizerIndex is the selected table row: phases first, then the gate.
func (f *roleForm) customizerIndex() int {
	phases := len(f.customizerPhases())
	if f.final != nil && f.scope == scopeFinal {
		return phases
	}
	if f.planning && f.phase >= 0 && f.phase < phases {
		return f.phase
	}
	return 0
}

// selectCustomizerRow loads the selected row's lineup into the editor state.
func (f *roleForm) selectCustomizerRow(index int) {
	phases := f.customizerPhases()
	if f.final != nil && index == len(phases) {
		f.scope = scopeFinal
		f.syncFinalRoles()
		return
	}
	if index < 0 || index >= len(phases) {
		return
	}
	f.scope = scopePhase
	if f.planning {
		f.phase = index
		f.loadPhase()
	} else {
		f.phase = 0
	}
}

// moveCustomizer moves the selected row without leaving the table.
func (f *roleForm) moveCustomizer(delta int) {
	count := f.customizerRowCount()
	if count == 0 {
		return
	}
	f.saveCurrent()
	f.selectCustomizerRow((f.customizerIndex() + delta + count) % count)
	f.cursor = 0
	f.errMsg = ""
}

// openCustomizerEditor opens the model picker for the selected row. It mirrors
// the Launchpad's provisional first reviewer without falling back to run scope.
func (f *roleForm) openCustomizerEditor(index int) {
	roles := f.editingRoles()
	if index > 0 && len(roles.Reviewers) == 0 {
		role := f.opts.catalog.DefaultReviewer(roles.Worker)
		f.editor = newRoleEditor(f.opts.catalog, role, 1, f.width)
		f.editor.targetLabel = f.modelPickerTitle(index)
		return
	}
	f.editRole(index)
}

// customizerBaseline is the run-wide lineup a phase inherits. Worker and
// reviewer values come from the run row; cadence is the value most phases
// share, so one edited phase does not turn the whole table into overrides.
func (f *roleForm) customizerBaseline() orchestrate.PhaseLineup {
	if !f.planning {
		return f.profileBaseline()
	}
	roles := f.roles
	if f.hasRunRow() {
		roles = f.runRoles
	}
	return orchestrate.PhaseLineup{
		Worker:    roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
		Cadence:   f.baselineCadence(),
	}
}

// profileBaseline is the selected preset's lineup for a run that does not plan
// a roster per phase. A resume keeps its saved lineup instead.
func (f *roleForm) profileBaseline() orchestrate.PhaseLineup {
	phase := f.currentPhase()
	if style, ok := f.selectedStyle(); ok && f.opts.resume == nil {
		if lineup, found := orchestrate.FindLineup(style.Roster, phase.Number); found {
			return lineup
		}
		if !style.Roles.Worker.IsZero() {
			lineup := style.Roles.ForPhase(phase.Number, phase.Name)
			if lineup.Cadence == "" {
				lineup.Cadence = f.defaultCadence()
			}
			return lineup
		}
	}
	roles := f.roles
	return orchestrate.PhaseLineup{
		Worker:    roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), roles.Reviewers...),
		Cadence:   f.effectiveCadence(roles.Cadence),
	}
}

// baselineCadence is the cadence most phases share. Ties keep the first phase's
// value, so the baseline stays stable while a person edits one row.
func (f *roleForm) baselineCadence() string {
	if !f.planning {
		return f.effectiveCadence(f.roles.Cadence)
	}
	counts := make(map[string]int, len(f.phases))
	order := make([]string, 0, len(f.phases))
	for _, phase := range f.phases {
		cadence := f.defaultCadence()
		if lineup, ok := orchestrate.FindLineup(f.roster, phase.Number); ok {
			cadence = f.effectiveCadence(lineup.Cadence)
		}
		if _, seen := counts[cadence]; !seen {
			order = append(order, cadence)
		}
		counts[cadence]++
	}
	best := ""
	for _, cadence := range order {
		if best == "" || counts[cadence] > counts[best] {
			best = cadence
		}
	}
	if best == "" {
		return f.defaultCadence()
	}
	return best
}

// customizerFinalBaseline is the gate's planned lineup before a person's
// edits. The fresh draft replans it from the current phase roster, so a phase
// override can also move the gate's fallback agents.
func (f *roleForm) customizerFinalBaseline() *orchestrate.FinalLineup {
	if f.final == nil {
		return nil
	}
	if f.opts.resume != nil && f.opts.plan != nil && f.opts.plan.Final != nil {
		final := f.opts.plan.Final.Clone()
		return &final
	}
	choice, ok := f.selectedStyle()
	if !ok || f.draft == nil {
		return nil
	}
	d := orchestrate.NewDraft(choice, f.phases)
	if f.planning {
		for _, lineup := range f.draft.Roster() {
			d.SetPhase(lineup)
		}
	} else if phase := f.currentPhase(); phase.Number > 0 {
		d.SetPhase(f.roles.ForPhase(phase.Number, phase.Name))
	}
	d.SetTeams(f.draft.Teams())
	return d.Final()
}

// effectiveCadence is a phase's cadence with its default filled in.
func (f *roleForm) effectiveCadence(cadence string) string {
	if cadence == "" {
		return f.defaultCadence()
	}
	return cadence
}

// resetCustomizerRow restores the selected row to the run-wide baseline.
func (f *roleForm) resetCustomizerRow() {
	if f.draft == nil {
		return
	}
	base := f.customizerBaseline()
	if f.scope == scopeFinal {
		if f.final == nil {
			return
		}
		if planned := f.customizerFinalBaseline(); planned != nil {
			base = orchestrate.PhaseLineup{
				Worker:    planned.Worker,
				Reviewers: planned.Reviewers,
			}
		}
		f.draft.SetFinal(base.Worker, base.Reviewers, false)
		f.syncFromDraft()
		f.syncFinalRoles()
		f.errMsg = ""
		return
	}
	phase := f.currentPhase()
	lineup := base
	lineup.Phase = phase.Number
	lineup.PhaseName = phase.Name
	lineup.Profile = ""
	f.draft.SetPhase(lineup)
	f.syncFromDraft()
	if f.planning {
		f.loadPhase()
	} else {
		f.roles = orchestrate.Roles{
			Worker:    base.Worker,
			Reviewers: append([]orchestrate.Role(nil), base.Reviewers...),
			Cadence:   base.Cadence,
			MaxRounds: f.currentMaxRounds(),
		}
	}
	f.errMsg = ""
}

// viewCustomizer renders the Phase Customizer: a header, the aligned phase
// table, a two-line context note, and the table's keys.
func (f *roleForm) viewCustomizer(width int) string {
	content := contentWidth(width, customizerMaxWidth)
	widths := customizerWidths(content)
	f.footerLines = 1

	var b strings.Builder
	b.WriteString(f.renderHeader(content))
	b.WriteString("\n\n")
	b.WriteString(f.renderCustomizerTable(widths))
	b.WriteByte('\n')
	if context := f.renderCustomizerContext(widths); context != "" {
		b.WriteString(context)
		b.WriteByte('\n')
	}
	if f.errMsg != "" {
		b.WriteString("\n")
		b.WriteString(failStyle.Render("  " + f.errMsg))
		b.WriteByte('\n')
	}
	if f.discoveryNote != "" {
		b.WriteString("\n")
		b.WriteString(subtleStyle.Render("  " + f.discoveryNote))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(f.customizerHints(content))
	b.WriteByte('\n')
	return b.String()
}

// renderCustomizerTable draws the column header, one line per phase, a divider,
// and the final gate row when the gate is on.
func (f *roleForm) renderCustomizerTable(widths customizerColumnWidths) string {
	phases := f.customizerPhases()
	selected := f.customizerIndex()
	lines := make([]string, 0, len(phases)+3)
	lines = append(lines, customizerHeader(widths))
	for i, phase := range phases {
		lines = append(lines, f.customizerPhaseRow(phase, i == selected, widths))
	}
	if f.final != nil {
		lines = append(lines, subtleStyle.Render(strings.Repeat("─", widths.total())))
		lines = append(lines, f.customizerFinalRow(selected == len(phases), widths))
	}
	return strings.Join(lines, "\n")
}

// customizerHeader is the table's column labels.
func customizerHeader(widths customizerColumnWidths) string {
	return "  " + strings.Join([]string{
		padCell(labelStyle.Render("#"), widths.num),
		padCell(labelStyle.Render("PHASE"), widths.phase),
		padCell(labelStyle.Render("RISK"), widths.risk),
		padCell(labelStyle.Render("BUILD"), widths.build),
		padCell(labelStyle.Render("REVIEW"), widths.review),
	}, "  ")
}

// customizerPhaseRow draws one phase with muted default cells and accented
// per-phase overrides.
func (f *roleForm) customizerPhaseRow(
	phase change.Phase,
	selected bool,
	widths customizerColumnWidths,
) string {
	marker := "  "
	if selected {
		marker = selectedStyle.Render("▸ ")
	}
	nameStyle := valueStyle
	if selected {
		nameStyle = selectedStyle
	}
	lineup, _ := f.savedLineup(phase)
	base := f.customizerBaseline()
	return marker + strings.Join([]string{
		padCell(subtleStyle.Render(strconv.Itoa(phase.Number)), widths.num),
		padCell(nameStyle.Render(fit(phase.Name, widths.phase)), widths.phase),
		padCell(customizerRiskCell(phase.Ratings().Risk, widths.risk), widths.risk),
		padCell(f.customizerBuildCell(lineup.Worker, base.Worker, widths.build), widths.build),
		padCell(f.customizerReviewCell(lineup, base, widths.review), widths.review),
	}, "  ")
}

// customizerFinalRow draws the gate after a divider. Its default is the
// planned gate, not the gate as edited.
func (f *roleForm) customizerFinalRow(selected bool, widths customizerColumnWidths) string {
	marker := "  "
	if selected {
		marker = selectedStyle.Render("▸ ")
	}
	nameStyle := valueStyle
	if selected {
		nameStyle = selectedStyle
	}
	return marker + strings.Join([]string{
		padCell(subtleStyle.Render("─"), widths.num),
		padCell(nameStyle.Render(fit("Final gate", widths.phase)), widths.phase),
		padCell("", widths.risk),
		padCell(f.customizerFinalBuildCell(widths.build), widths.build),
		padCell(f.customizerFinalReviewCell(widths.review), widths.review),
	}, "  ")
}

// savedLineup is the lineup a row currently carries.
func (f *roleForm) savedLineup(phase change.Phase) (orchestrate.PhaseLineup, bool) {
	if f.planning {
		return orchestrate.FindLineup(f.roster, phase.Number)
	}
	return orchestrate.PhaseLineup{
		Phase:     phase.Number,
		PhaseName: phase.Name,
		Worker:    f.roles.Worker,
		Reviewers: append([]orchestrate.Role(nil), f.roles.Reviewers...),
		Cadence:   f.effectiveCadence(f.roles.Cadence),
	}, true
}

// customizerRiskCell colors the phase's risk level, leaving low risk quiet.
func customizerRiskCell(level change.Level, width int) string {
	if level == "" {
		return ""
	}
	return riskStyle(level).Render(fit(level.Badge(), width))
}

// customizerBuildCell says "default" when the worker matches the run baseline
// and shows the concrete worker with an override marker otherwise.
func (f *roleForm) customizerBuildCell(worker, base orchestrate.Role, width int) string {
	if worker == base {
		return subtleStyle.Render(fit("default", width))
	}
	identity := f.roleIdentity(worker)
	if identity == "" {
		identity = "none"
	}
	marker := ""
	if width > 2 {
		identity = fit(identity, width-2)
		marker = " *"
	}
	return accentStyle.Render(identity + marker)
}

// customizerReviewCell says "default" when the reviewer list and cadence match
// the run baseline. No reviewers warns because nothing reviews the phase.
func (f *roleForm) customizerReviewCell(
	lineup, base orchestrate.PhaseLineup,
	width int,
) string {
	if len(lineup.Reviewers) == 0 {
		return warnStyle.Render(fit("no review", width))
	}
	cadence := f.effectiveCadence(lineup.Cadence)
	baseCadence := f.effectiveCadence(base.Cadence)
	if cadence == baseCadence && slices.Equal(lineup.Reviewers, base.Reviewers) {
		return subtleStyle.Render(fit("default", width))
	}
	text := ansi.Strip(f.rolePills(lineup.Reviewers))
	if cadence != baseCadence {
		text += " · " + cadenceDisplay(cadence)
	}
	marker := ""
	if width > 2 {
		text = fit(text, width-2)
		marker = " *"
	}
	return accentStyle.Render(text + marker)
}

// customizerFinalBuildCell compares the gate's worker with its planned worker.
func (f *roleForm) customizerFinalBuildCell(width int) string {
	if f.final == nil {
		return ""
	}
	base := f.customizerFinalBaseline()
	if base != nil && f.final.Worker == base.Worker {
		return subtleStyle.Render(fit("default", width))
	}
	identity := f.roleIdentity(f.final.Worker)
	if identity == "" {
		identity = "none"
	}
	marker := ""
	if width > 2 {
		identity = fit(identity, width-2)
		marker = " *"
	}
	return accentStyle.Render(identity + marker)
}

// customizerFinalReviewCell compares the gate's reviewers with its planned
// reviewers. An empty gate warns instead of claiming a review.
func (f *roleForm) customizerFinalReviewCell(width int) string {
	if f.final == nil {
		return ""
	}
	if len(f.final.Reviewers) == 0 {
		return warnStyle.Render(fit("no review", width))
	}
	base := f.customizerFinalBaseline()
	if base != nil && slices.Equal(f.final.Reviewers, base.Reviewers) {
		return subtleStyle.Render(fit("default", width))
	}
	text := ansi.Strip(f.rolePills(f.final.Reviewers))
	marker := ""
	if width > 2 {
		text = fit(text, width-2)
		marker = " *"
	}
	return accentStyle.Render(text + marker)
}

// renderCustomizerContext draws the two-line note for the selected row.
func (f *roleForm) renderCustomizerContext(widths customizerColumnWidths) string {
	phases := f.customizerPhases()
	index := f.customizerIndex()
	if f.final != nil && index == len(phases) {
		return f.renderCustomizerFinalContext(widths.total())
	}
	if index < 0 || index >= len(phases) {
		return ""
	}
	phase := phases[index]
	done, total := phaseCounts(phase)
	line := fmt.Sprintf("%d/%d tasks", done, total)
	if badges := ratingBadges(phase.Ratings()); badges != "" {
		line += " · " + badges
	}
	reason := trimRatingReason(phase.RiskReason)
	if reason == "" {
		reason = trimRatingReason(phase.ComplexityReason)
	}
	if reason != "" {
		line += " · " + reason
	}
	lines := []string{fit(subtleStyle.Render("  "+line), widths.total())}
	next := taskText(phase.Tasks, f.nextTaskLine(phase))
	switch {
	case next != "":
		lines = append(lines, "  "+selectedStyle.Render("[ ] "+fit(next, widths.total()-6)))
	case total > 0:
		lines = append(lines, "  "+okStyle.Render("all tasks done"))
	default:
		lines = append(lines, subtleStyle.Render("  no tasks"))
	}
	return strings.Join(lines, "\n")
}

// renderCustomizerFinalContext describes the selected final gate.
func (f *roleForm) renderCustomizerFinalContext(width int) string {
	if f.final == nil {
		return ""
	}
	source := "reviewers set for the gate"
	switch f.final.ReviewersFrom {
	case orchestrate.FinalReviewersFromRun:
		source = "reviewers from run"
	case orchestrate.FinalReviewersFromPair:
		source = "reviewers from pair"
	}
	line := "Final gate · " + source
	if note := orchestrate.FinalWorkerNote(f.final); note != "" {
		line += " · " + note
	}
	second := "verify runs after the last phase"
	if !f.hasFinalReviewers() {
		second = "no reviewers · verify still runs"
	}
	return fit(subtleStyle.Render("  "+line), width) + "\n" + fit(subtleStyle.Render("  "+second), width)
}

// customizerHints is the phase table's plain key footer.
func (f *roleForm) customizerHints(width int) string {
	return renderFooterHints([]KeyHelp{
		{Key: "↑/↓", Action: "row"},
		{Key: "w", Action: "worker"},
		{Key: "r", Action: "reviewer"},
		{Key: "c", Action: "cadence"},
		{Key: "x", Action: "reset"},
		{Key: "s", Action: "start"},
		{Key: "esc", Action: "done"},
	}, width)
}

// launchpadRoles is the lineup the Launchpad's worker and reviewer rows show.
// A resume that stops at the final gate edits that gate instead of the run.
func (f *roleForm) launchpadRoles() orchestrate.Roles {
	switch {
	case f.scope == scopeFinal:
		return f.finalRoles
	case f.hasRunRow():
		return f.runRoles
	default:
		return f.roles
	}
}

// launchpadWorkerValue is the worker identity, plus an override count when the
// saved phases do not all share one worker.
func (f *roleForm) launchpadWorkerValue(roles orchestrate.Roles) string {
	value := f.roleIdentity(roles.Worker)
	if value == "" {
		return subtleStyle.Render("none")
	}
	if overrides := f.workerOverrides(roles.Worker); overrides > 0 {
		value += subtleStyle.Render(fmt.Sprintf(
			" + %d override%s",
			overrides,
			plural(overrides),
		))
	}
	return value
}

// launchpadWorkerMeta names what the worker row affects.
func (f *roleForm) launchpadWorkerMeta() string {
	switch {
	case f.scope == scopeFinal:
		return "final gate"
	case f.hasRunRow():
		return fmt.Sprintf("all %d phases", len(f.phases))
	case f.single():
		return "single session"
	default:
		return "current phase"
	}
}

// launchpadReviewerValue is the reviewer identity or the reason nothing
// reviews. A change-cadence run reviews at the final gate, so its row names
// that gate instead of reviewers that never run.
func (f *roleForm) launchpadReviewerValue(roles orchestrate.Roles) string {
	cadence := f.runCadence()
	if f.scope != scopeFinal && cadence == config.CadenceChange {
		if f.final == nil || len(f.final.Reviewers) == 0 {
			return warnStyle.Render("no review")
		}
		return f.rolePills(f.final.Reviewers)
	}
	if len(roles.Reviewers) == 0 {
		return warnStyle.Render("no review")
	}
	value := f.rolePills(roles.Reviewers)
	if overrides := f.reviewerOverrides(roles.Reviewers); overrides > 0 {
		value += subtleStyle.Render(fmt.Sprintf(
			" + %d override%s",
			overrides,
			plural(overrides),
		))
	}
	return value
}

// launchpadReviewerMeta names when the reviewers run.
func (f *roleForm) launchpadReviewerMeta() string {
	if f.scope == scopeFinal {
		return "final gate"
	}
	roles := f.launchpadRoles()
	cadence := f.runCadence()
	if cadence == config.CadenceChange {
		if f.final == nil || len(f.final.Reviewers) == 0 {
			return "verify still runs"
		}
		return "final gate only"
	}
	if len(roles.Reviewers) == 0 {
		return "verify still runs"
	}
	return cadenceDisplay(cadence)
}

// workerOverrides counts saved phases whose worker differs from base.
func (f *roleForm) workerOverrides(base orchestrate.Role) int {
	if !f.planning || f.scope == scopeFinal {
		return 0
	}
	count := 0
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if ok && lineup.Worker != base {
			count++
		}
	}
	return count
}

// reviewerOverrides counts saved phases whose reviewers differ from base.
func (f *roleForm) reviewerOverrides(base []orchestrate.Role) int {
	if !f.planning || f.scope == scopeFinal {
		return 0
	}
	count := 0
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if ok && !slices.Equal(lineup.Reviewers, base) {
			count++
		}
	}
	return count
}

// plural returns "" for one and "s" otherwise.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// runCadence is the cadence shared by every phase, or "custom" when they
// differ. It reads the saved roster so a phase override is visible here.
func (f *roleForm) runCadence() string {
	if f.scope == scopeFinal {
		return config.CadenceChange
	}
	if !f.planning {
		if f.roles.Cadence != "" {
			return f.roles.Cadence
		}
		return f.defaultCadence()
	}
	cadence := ""
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if !ok {
			continue
		}
		value := lineup.Cadence
		if value == "" {
			value = f.defaultCadence()
		}
		if cadence == "" {
			cadence = value
			continue
		}
		if cadence != value {
			return "custom"
		}
	}
	if cadence == "" {
		return f.defaultCadence()
	}
	return cadence
}

// runCadenceNote explains a suggested cadence when every phase shares it.
func (f *roleForm) runCadenceNote() string {
	if !f.planning || f.scope == scopeFinal {
		return ""
	}
	note := ""
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if !ok {
			continue
		}
		phaseNote := cadenceSuggestionNote(lineup)
		if phaseNote == "" {
			continue
		}
		if note == "" {
			note = phaseNote
			continue
		}
		if note != phaseNote {
			return ""
		}
	}
	return note
}

// cadenceDisplay words a cadence for the Launchpad row.
func cadenceDisplay(cadence string) string {
	switch cadence {
	case config.CadenceChange:
		return "final gate only"
	case config.CadencePhase:
		return "every phase"
	case config.CadenceTask:
		return "every task"
	default:
		return "custom"
	}
}

// renderLaunchpadControls draws the preset, worker, reviewer, cadence, and team
// rows. Single-session runs hide the reviewer and cadence controls.
func (f *roleForm) renderLaunchpadControls(width int) string {
	lines := make([]string, 0, 5)
	if preset := f.renderPresetRow(width); preset != "" {
		lines = append(lines, preset)
	}
	roles := f.launchpadRoles()
	workerLabel := "Worker"
	if f.single() {
		workerLabel = "Harness"
	}
	lines = append(lines, renderOptionRow(
		workerLabel,
		f.launchpadWorkerValue(roles),
		f.launchpadWorkerMeta(),
		"w",
		width,
	))
	if !f.single() {
		lines = append(lines, renderOptionRow(
			"Reviewers",
			f.launchpadReviewerValue(roles),
			f.launchpadReviewerMeta(),
			"r",
			width,
		))
		if f.scope != scopeFinal {
			lines = append(lines, renderOptionRow(
				"Cadence",
				subtleStyle.Render("◀ ")+valueStyle.Render(cadenceDisplay(f.runCadence()))+
					subtleStyle.Render(" ▶"),
				f.runCadenceNote(),
				"c",
				width,
			))
		}
	}
	if f.showTeams() {
		lines = append(lines, renderOptionRow(
			"Teams",
			valueStyle.Render(fmt.Sprintf("%d/%d", f.teams, f.teamLimit())),
			"",
			"t",
			width,
		))
	}
	return strings.Join(lines, "\n")
}

// renderPresetRow draws the run preset switcher and its source note.
func (f *roleForm) renderPresetRow(width int) string {
	choices := f.startChoices()
	if len(choices) == 0 {
		return ""
	}
	value := f.styleLabel()
	if pair := f.pairRecord(); pair != nil && strings.TrimSpace(pair.Name) != "" {
		value = "Pair: " + pair.Name
	}
	if len(choices) > 1 && f.opts.resume == nil {
		value = "◀ " + value + " ▶"
	}
	note := ""
	switch {
	case f.opts.profileSource != "" && f.opts.profileName != "":
		note = f.opts.profileName + " from " + f.opts.profileSource
	case f.opts.resume != nil:
		note = "saved run"
	}
	return renderOptionRow("Preset", selectedStyle.Render(value), note, "", width)
}

// renderOptionRow aligns a label, its value, a muted note, and an optional key.
func renderOptionRow(label, value, note, key string, width int) string {
	labelCell := labelStyle.Render(padRight(label, launchpadLabelWidth))
	left := labelCell + "  " + value
	right := ""
	if note != "" {
		right = subtleStyle.Render(note)
	}
	if key != "" {
		if right != "" {
			right += "  "
		}
		right += hintKeyStyle.Render("[" + key + "]")
	}
	if right == "" {
		return fit(left, width)
	}
	gap := width - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		// Drop the note before losing the action key.
		if note != "" {
			right = hintKeyStyle.Render("[" + key + "]")
			gap = width - lipgloss.Width(left) - lipgloss.Width(right)
		}
		if gap < 1 {
			return fit(left, width)
		}
	}
	return left + strings.Repeat(" ", gap) + right
}

// padRight pads text to width using display cells, leaving long text alone.
func padRight(text string, width int) string {
	if w := lipgloss.Width(text); w < width {
		return text + strings.Repeat(" ", width-w)
	}
	return text
}

// renderNextUp shows the current phase and its first open task in two lines.
func (f *roleForm) renderNextUp(width int) string {
	phase := f.currentPhase()
	if phase.Number == 0 && phase.Name == "" {
		return ""
	}
	done, total := phaseCounts(phase)
	label := labelStyle.Render(padRight("Next up", launchpadLabelWidth))
	line := label + "  " + valueStyle.Render(PhaseLabel(phase.Number, phase.Name)) +
		subtleStyle.Render(fmt.Sprintf(" · %d/%d tasks", done, total))
	lines := []string{fit(line, width)}
	indent := strings.Repeat(" ", launchpadLabelWidth+2)
	if text := taskText(phase.Tasks, f.nextTaskLine(phase)); text != "" {
		lines = append(lines, indent+selectedStyle.Render("[ ] "+fit(text, max(width-launchpadLabelWidth-2, 8))))
	} else if total > 0 {
		lines = append(lines, indent+okStyle.Render("all tasks done"))
	}
	return strings.Join(lines, "\n")
}

// taskText returns the text of the task at line, or "" when it is missing.
func taskText(tasks []change.Task, line int) string {
	for _, task := range tasks {
		if task.Line == line {
			return task.Text
		}
	}
	return ""
}

// roleIdentity is a role's concrete label, with a missing-harness note.
func (f *roleForm) roleIdentity(role orchestrate.Role) string {
	if role.IsZero() {
		return ""
	}
	identity := styledRoleLabel(role, f.opts.catalog)
	if choice, ok := f.opts.catalog.Harness(role.Harness); ok && choice.Missing() {
		identity += subtleStyle.Render(" (not installed)")
	}
	return identity
}

// cycleRunCadence advances every phase's review cadence together. A mixed
// roster cycles back to the final-gate default first.
func (f *roleForm) cycleRunCadence() {
	if f.single() || f.scope == scopeFinal {
		return
	}
	next := config.CadenceChange
	switch f.runCadence() {
	case config.CadenceChange:
		next = config.CadencePhase
	case config.CadencePhase:
		next = config.CadenceTask
	case config.CadenceTask:
		next = config.CadenceChange
	}
	f.applyRunCadence(next)
}

// applyRunCadence writes one cadence to every phase and replans the final gate.
func (f *roleForm) applyRunCadence(cadence string) {
	if f.draft == nil {
		f.roles.Cadence = cadence
		f.errMsg = ""
		return
	}
	if !f.planning {
		f.roles.Cadence = cadence
		f.savePhaseEdit()
		f.errMsg = ""
		return
	}
	for _, lineup := range f.draft.Roster() {
		lineup.Cadence = cadence
		f.draft.SetPhase(lineup)
	}
	f.syncFromDraft()
	f.loadPhase()
	f.loadRun()
	f.errMsg = ""
}

// removeLastReviewer deletes the final reviewer in the edited lineup.
func (f *roleForm) removeLastReviewer() {
	roles := f.editingRoles()
	if len(roles.Reviewers) == 0 {
		return
	}
	f.removeReviewer(len(roles.Reviewers))
}

// openLaunchpadEditor opens the model picker for the run-wide worker or the
// first reviewer. A run with no reviewer opens a provisional one that is only
// saved when the person confirms it.
func (f *roleForm) openLaunchpadEditor(index int) {
	if f.scope != scopeFinal {
		switch {
		case f.hasRunRow():
			f.scope = scopeRun
			f.loadRun()
		case f.planning:
			f.scope = scopePhase
			f.loadPhase()
		}
	}
	roles := f.editingRoles()
	if index > 0 && len(roles.Reviewers) == 0 {
		role := f.opts.catalog.DefaultReviewer(roles.Worker)
		f.editor = newRoleEditor(f.opts.catalog, role, 1, f.width)
		f.editor.targetLabel = f.modelPickerTitle(index)
		return
	}
	f.editRole(index)
}

// modelPickerTitle names the slot the model picker edits, including the phase
// or gate it belongs to.
func (f *roleForm) modelPickerTitle(index int) string {
	role := "Worker"
	if index > 0 {
		role = "Reviewer"
	}
	switch {
	case f.single():
		return "Harness"
	case f.scope == scopeFinal:
		return role + " (Final gate)"
	case f.scope == scopeRun:
		return role + " (all phases)"
	case f.planning && f.scope == scopePhase:
		phase := f.currentPhase()
		return role + " (" + PhaseLabel(phase.Number, phase.Name) + ")"
	default:
		return role
	}
}

// renderAgentConfig draws the worker/harness and reviewer cards.
func (f *roleForm) renderAgentConfig(b *strings.Builder, width int) {
	if f.scope == scopeRun {
		b.WriteString(subtleStyle.Render(fit(
			"Worker and reviewers apply to every phase. Select a phase to edit one alone.",
			width,
		)))
		b.WriteString("\n\n")
		if f.runWorkerMixed || f.runReviewersMixed {
			b.WriteString(warnStyle.Render(fit(
				"Mixed across phases · confirming an edit applies this run lineup to every phase.",
				width,
			)))
			b.WriteString("\n\n")
		}
	}
	roles := f.editingRoles()
	workerLabel := "Worker"
	if f.single() {
		workerLabel = "Harness"
	}
	b.WriteString(labelStyle.Render(workerLabel))
	b.WriteByte('\n')
	f.renderAgentCard(b, width, 0, roles.Worker, f.scope == scopeRun && f.runWorkerMixed)

	if !f.single() {
		b.WriteString("\n")
		if f.reviewersHidden() {
			b.WriteString(labelStyle.Render("Reviewers"))
			b.WriteByte('\n')
			f.renderHiddenReviewers(b, width)
			return
		}
		label := "Reviewers"
		if f.opts.gate {
			label = "Final reviewers"
		}
		reviewerLabel := fmt.Sprintf("%s (%d)", label, len(roles.Reviewers))
		if f.scope == scopeRun && f.runReviewersMixed {
			reviewerLabel += warnStyle.Render(" · mixed across phases")
		}
		b.WriteString(labelStyle.Render(reviewerLabel))
		b.WriteByte('\n')
		if len(roles.Reviewers) == 0 {
			none, style := "  none · verify still runs", subtleStyle
			if f.opts.gate && !f.opts.finalVerify {
				none, style = "  none · the gate has nothing to run", warnStyle
			}
			b.WriteString(style.Render(none))
			b.WriteByte('\n')
		}
		for i, reviewer := range roles.Reviewers {
			f.renderAgentCard(
				b, width, i+1, reviewer,
				f.scope == scopeRun && f.runReviewersMixed,
			)
		}
		f.renderAgentRow(b, width, f.addIndex(), "+ Add reviewer")
	}
}

// renderHiddenReviewers draws the one line that explains where a change-cadence
// phase's review happens, and the key that gives the phase its own reviewers
// again. The saved reviewers stay in the lineup.
func (f *roleForm) renderHiddenReviewers(b *strings.Builder, width int) {
	line := f.hiddenReviewerLine()
	b.WriteString(subtleStyle.Render(fit("  "+line, width)))
	b.WriteByte('\n')
}

// hiddenReviewerLine names the final gate when the form can see it. A boundary
// picker edits one phase and carries no run plan, so it cannot name the gate's
// agents, only point at the gate.
func (f *roleForm) hiddenReviewerLine() string {
	switch {
	case f.final != nil && len(f.final.Reviewers) > 0:
		return fmt.Sprintf(
			"The final gate reviews this phase (%s). Press c to review it on its own.",
			f.rolePills(f.final.Reviewers),
		)
	case f.final == nil && f.boundary():
		return "The final gate reviews this phase. Press c to review it on its own."
	default:
		return "none · verify still runs"
	}
}

// renderAgentCard draws one role as a primary identity line and a muted
// telemetry line. A mixed run card names the state instead of presenting one
// phase's value as the saved lineup.
func (f *roleForm) renderAgentCard(
	b *strings.Builder,
	width, index int,
	role orchestrate.Role,
	mixed bool,
) {
	identity, detail := f.roleLines(role)
	if mixed {
		identity = warnStyle.Render("mixed across phases") +
			subtleStyle.Render(" · ") + identity
	}
	f.renderAgentRow(b, width, index, identity)
	if detail != "" {
		b.WriteString(subtleStyle.Render(fit("    "+detail, width)))
		b.WriteByte('\n')
	}
}

// renderAgentRow draws one selectable agent line. Only the focused agents pane
// shows a cursor, so a phase row and an agent row never compete for attention.
func (f *roleForm) renderAgentRow(b *strings.Builder, width, index int, label string) {
	selected := f.cursor == index
	focused := f.focus == focusAgents
	marker := "  "
	if selected && focused {
		marker = "▸ "
	}
	b.WriteString(selectionStyle(selected, focused).Render(marker + fit(label, max(width-2, 8))))
	b.WriteByte('\n')
}

// hasMasterPane reports whether the form has more than the current lineup to
// show. The Launchpad always shows the run-wide controls; the boundary picker
// uses this to decide whether it has a roster to draw.
func (f *roleForm) hasMasterPane() bool {
	return f.planning || f.final != nil
}

// paneTitle is the heading for a single-lineup picker.
func (f *roleForm) paneTitle() string {
	if f.opts.gate {
		return "Final Gate Assignment"
	}
	return "Agents"
}

// startHints renders the Launchpad's primary action and its plain key hints.
func (f *roleForm) startHints(width int) string {
	label := "Start"
	if f.opts.resume != nil {
		label = "Resume"
	}
	primary := selectedStyle.Render("[ enter  " + label + " ]")
	pairs := []KeyHelp{{Key: "w", Action: "worker"}}
	if !f.single() {
		pairs = append(pairs, KeyHelp{Key: "r", Action: "reviewer"})
		if f.scope != scopeFinal {
			pairs = append(pairs, KeyHelp{Key: "c", Action: "cadence"})
		}
	}
	if f.showTeams() {
		pairs = append(pairs, KeyHelp{Key: "t", Action: "teams"})
	}
	if f.canCustomize() {
		pairs = append(pairs, KeyHelp{Key: "p", Action: "phases"})
	}
	pairs = append(pairs, KeyHelp{Key: "esc", Action: "cancel"})
	room := width - lipgloss.Width(primary) - 2
	hints := renderFooterHints(pairs, room)
	if hints == "" {
		return fit(primary, width)
	}
	return fit(primary+"  "+hints, width)
}

// renderHeader draws the Launchpad title bar and the notes a person needs
// before starting: pair details, gate warnings, and resume state.
func (f *roleForm) renderHeader(width int) string {
	if width < 40 {
		width = 40
	}
	title := "Implement"
	if f.opts.change != "" {
		title += "  " + f.opts.change
	}
	if f.opts.resume != nil {
		title = "Resume"
		if f.opts.change != "" {
			title += "  " + f.opts.change
		}
	}

	var meta []string
	if f.opts.brief != nil {
		phases := len(f.opts.brief.Phases)
		if phases == 0 && f.opts.brief.Phase.Number > 0 {
			phases = 1
		}
		if phases > 0 {
			meta = append(meta, fmt.Sprintf("%d phase%s", phases, plural(phases)))
		}
		meta = append(meta, fmt.Sprintf("%d/%d tasks", f.opts.brief.Done, f.opts.brief.Total))
		if badges := ratingBadges(f.opts.brief.Ratings); badges != "" {
			meta = append(meta, badges)
		}
	}
	if !f.single() {
		if rounds := f.currentMaxRounds(); rounds > 0 {
			meta = append(meta, fmt.Sprintf("max %d rounds", rounds))
		}
	}
	lines := []string{renderHeaderBar(title, strings.Join(meta, " · "), width)}

	if f.opts.resume != nil {
		resume := f.opts.resume
		lines = append(lines, labelStyle.Render("Resume: ")+subtleStyle.Render(resumeSummary(resume)))
		if resume.StopReason != "" {
			lines = append(lines, labelStyle.Render("Stopped: ")+subtleStyle.Render(resume.StopReason))
		}
	}
	if pair := f.pairLine(width); pair != "" {
		lines = append(lines, pair)
	}
	if !f.single() {
		if style, ok := f.selectedStyle(); ok && style.Gate != nil {
			lines = append(lines, warnStyle.Render(fit("⛔ "+style.Gate.Text, max(width-2, 20))))
		}
		if style, ok := f.selectedStyle(); ok && style.ChecksFrom != "" {
			lines = append(lines, subtleStyle.Render(fit(style.ChecksFrom, max(width-2, 20))))
		}
		for _, warning := range f.pairWarnings() {
			lines = append(lines, warnStyle.Render(fit("⚠ "+warning.Text, max(width-2, 20))))
		}
	}
	if f.runWorkerMixed || f.runReviewersMixed {
		lines = append(lines, warnStyle.Render(fit(
			"Mixed across phases · confirming an edit applies the run lineup to every phase.",
			width,
		)))
	}
	return strings.Join(lines, "\n")
}

// resumeSummary formats the active position of a resumed run.
func resumeSummary(resume *ResumeInfo) string {
	if resume.Stage != "" {
		return fmt.Sprintf("run %s · %s · round %d", resume.ID, resume.Stage, resume.Round)
	}
	return fmt.Sprintf(
		"run %s · phase %d task %d · round %d",
		resume.ID,
		resume.Phase,
		resume.Task,
		resume.Round,
	)
}

// renderResume draws the run being continued and why it stopped.
func (f *roleForm) renderResume(b *strings.Builder, width int) {
	resume := f.opts.resume
	b.WriteString(labelStyle.Render("Resume"))
	b.WriteString(subtleStyle.Render("  " + fit(resumeSummary(resume), width-10)))
	b.WriteByte('\n')
	if resume.StopReason != "" {
		b.WriteString(labelStyle.Render("Stopped"))
		b.WriteString(subtleStyle.Render("  " + fit(resume.StopReason, width-10)))
		b.WriteByte('\n')
	}
}

// renderPlan draws the selected phase's tasks and the latest handoff.
func (f *roleForm) renderPlan(b *strings.Builder, width int) {
	brief := f.opts.brief
	phase := f.currentPhase()
	done, total := phaseCounts(phase)
	b.WriteString(labelStyle.Render("Phase Tasks"))
	b.WriteString(subtleStyle.Render(fmt.Sprintf(
		"  (%d/%d) · %s",
		done,
		total,
		PhaseLabel(phase.Number, phase.Name),
	)))
	b.WriteByte('\n')
	renderPhaseRatingLine(b, "Complexity", phase.Complexity, phase.ComplexityReason, width)
	renderPhaseRatingLine(b, "Risk", phase.Risk, phase.RiskReason, width)
	nextLine := f.nextTaskLine(phase)
	start, end := planWindow(phase.Tasks, nextLine)
	if start > 0 {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("  … %d earlier tasks", start)))
		b.WriteByte('\n')
	}
	for _, task := range phase.Tasks[start:end] {
		marker := "     "
		if task.Line == nextLine {
			marker = "next "
		}
		box := "[ ]"
		if task.Done {
			box = "[x]"
		}
		text := fit(task.Text, width-11)
		switch {
		case task.Line == nextLine:
			b.WriteString(selectedStyle.Render("  " + marker + box + " " + text))
		case task.Done:
			b.WriteString(okStyle.Render("  " + marker + box + " " + text))
		default:
			b.WriteString(valueStyle.Render("  " + marker + box + " " + text))
		}
		b.WriteByte('\n')
	}
	if end < len(phase.Tasks) {
		b.WriteString(subtleStyle.Render(fmt.Sprintf(
			"  … %d more tasks · --print shows the full plan",
			len(phase.Tasks)-end,
		)))
		b.WriteByte('\n')
	}
	if brief.Handoff == nil {
		b.WriteString(subtleStyle.Render("  Handoff: none yet · first session for this change"))
		b.WriteByte('\n')
		return
	}
	b.WriteString(subtleStyle.Render("  Handoff: " + brief.Handoff.Name))
	b.WriteByte('\n')
	lines := nonEmptyLines(brief.Handoff.Body)
	const maxHandoffLines = 4
	for i := 0; i < len(lines) && i < maxHandoffLines; i++ {
		b.WriteString(subtleStyle.Render("    " + fit(lines[i], width-6)))
		b.WriteByte('\n')
	}
	if len(lines) > maxHandoffLines {
		b.WriteString(subtleStyle.Render(fmt.Sprintf(
			"    … %d more lines · --print shows the full plan",
			len(lines)-maxHandoffLines,
		)))
		b.WriteByte('\n')
	}
}

// nextTaskLine is the first open task in a phase. The brief names it for the
// run's starting phase; other phases use their own first open task.
func (f *roleForm) nextTaskLine(phase change.Phase) int {
	if f.opts.brief != nil && phase.Number == f.opts.brief.Phase.Number && f.opts.brief.Next.Line > 0 {
		return f.opts.brief.Next.Line
	}
	for _, task := range phase.Tasks {
		if !task.Done {
			return task.Line
		}
	}
	return 0
}

// selectionMarker is the cursor in the focused pane and a static bar in an
// unfocused one. It is blank when the row is not selected.
func selectionMarker(selected, focused bool) string {
	switch {
	case !selected:
		return "  "
	case focused:
		return "▸ "
	default:
		return "│ "
	}
}

// selectionStyle styles a selected row by pane focus.
func selectionStyle(selected, focused bool) lipgloss.Style {
	switch {
	case selected && focused:
		return selectedStyle
	case selected:
		return subtleStyle
	default:
		return valueStyle
	}
}

// renderRoster lists the run row, the phase rows, and the final gate row.
func (f *roleForm) renderRoster(b *strings.Builder, width int) {
	switch {
	case f.planning:
		if f.hasRunRow() {
			f.renderRunRow(b, width)
		}
		f.renderPhases(b, width)
	case f.opts.brief != nil:
		// A single phase still gets a row so the selection matches the detail
		// pane when the final gate is also on.
		phase := f.opts.brief.Phase
		done, total := phaseCounts(phase)
		lineup := orchestrate.PhaseLineup{
			Worker:    f.roles.Worker,
			Reviewers: f.roles.Reviewers,
			Cadence:   f.roles.Cadence,
		}
		f.renderRowBlock(b, width, rowBlock{
			title:    PhaseLabel(phase.Number, phase.Name),
			meta:     fmt.Sprintf("%d/%d tasks", done, total),
			pills:    f.phasePills(lineup),
			profile:  lineup.Profile,
			ratings:  phase.Ratings(),
			selected: f.scope != scopeFinal,
		})
	}
	if f.final == nil {
		return
	}
	b.WriteString(subtleStyle.Render(strings.Repeat("─", width)))
	b.WriteByte('\n')
	note := ""
	switch f.final.ReviewersFrom {
	case orchestrate.FinalReviewersFromRun:
		note = "reviewers from run"
	case orchestrate.FinalReviewersFromPair:
		note = "reviewers from pair"
	}
	note = withMeta(note, orchestrate.FinalWorkerNote(f.final))
	f.renderRowBlock(b, width, rowBlock{
		title:    "Final gate",
		pills:    f.finalPills(),
		note:     note,
		selected: f.scope == scopeFinal,
	})
}

// renderRunRow draws the All phases row: the run-wide worker and reviewers
// that a confirmation copies to every phase.
func (f *roleForm) renderRunRow(b *strings.Builder, width int) {
	f.renderRowBlock(b, width, rowBlock{
		title:    "All phases",
		pills:    f.runPills(),
		selected: f.scope == scopeRun,
	})
}

// runPills names the run-wide agents without claiming one phase's review
// timing, because run scope changes agents, not cadence. A change-cadence phase
// hides its own reviewers, so the run row does too and names the final review
// instead.
func (f *roleForm) runPills() string {
	worker := ""
	switch {
	case f.runWorkerMixed:
		worker = labelStyle.Render("build") + " " + warnStyle.Render("mixed across phases")
	case f.runRoles.Worker.Harness != "":
		worker = f.lineupPills(
			orchestrate.PhaseLineup{Worker: f.runRoles.Worker}, "build", "", subtleStyle,
		)
	default:
		return ""
	}
	separator := subtleStyle.Render(" · ")
	if f.runReviewersMixed {
		return worker + separator + warnStyle.Render("review mixed across phases")
	}
	changeCadence := f.runRoles.Cadence == "" || f.runRoles.Cadence == config.CadenceChange
	label := orchestrate.ReviewLabel(f.runRoles.Cadence, f.hasFinalReviewers())
	review := label
	style := subtleStyle
	switch {
	case changeCadence:
		if !f.hasFinalReviewers() {
			style = warnStyle
		}
	case len(f.runRoles.Reviewers) == 0:
		review = "no review"
		style = warnStyle
	default:
		review = labeledReview(label, f.rolePills(f.runRoles.Reviewers))
	}
	return worker + separator + style.Render(review)
}

// renderPhases lists every phase the run will cover in scannable three-line
// blocks: the title with its rating badges, the task badge, and the labeled
// pills that say who builds and who reviews.
func (f *roleForm) renderPhases(b *strings.Builder, width int) {
	limit := f.phaseWindow()
	start, end := windowRange(len(f.phases), f.phase, limit)
	if start > 0 {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
		b.WriteByte('\n')
	}
	for i := start; i < end; i++ {
		phase := f.phases[i]
		done, total := phaseCounts(phase)
		lineup, _ := orchestrate.FindLineup(f.roster, phase.Number)
		prefilled := ""
		if style, ok := f.selectedStyle(); ok {
			if entry, ok := orchestrate.FindLineup(style.Roster, phase.Number); ok {
				prefilled = entry.Profile
			}
		}
		f.renderRowBlock(b, width, rowBlock{
			title:     PhaseLabel(phase.Number, phase.Name) + groupSuffix(phase.Group),
			meta:      fmt.Sprintf("%d/%d tasks", done, total),
			pills:     f.phasePills(lineup),
			profile:   lineup.Profile,
			prefilled: prefilled,
			ratings:   phase.Ratings(),
			selected:  i == f.phase && f.scope == scopePhase,
		})
	}
	if end < len(f.phases) {
		b.WriteString(subtleStyle.Render(fmt.Sprintf("  ↓ %d more", len(f.phases)-end)))
		b.WriteByte('\n')
	}
}

// phaseWindow is how many phase rows fit in the form's height. It reserves
// room for the header, the footer, the pane borders, and the final gate row,
// which always shows. A zero height means the form has not seen a window size
// yet, so it uses a conservative default.
func (f *roleForm) phaseWindow() int {
	const (
		defaultRows = 6
		rowLines    = 3
	)
	if f.height <= 0 {
		return defaultRows
	}
	// Header (4 lines), a blank line, the wrapped footer and its blank line,
	// the pane border (2), the divider plus the final row (5), and the scroll
	// notes (2). The All phases row adds two lines when it is shown. A resume
	// adds a line to the header, and a stop reason adds another.
	footer := max(f.footerLines, 1)
	reserved := 4 + 1 + (1 + footer) + 2 + 5 + 2
	if f.hasRunRow() {
		reserved += 2
	}
	extra := 0
	if f.opts.resume != nil {
		extra = 1
		if f.opts.resume.StopReason != "" {
			extra = 2
		}
	}
	return min(max((f.height-reserved-extra)/rowLines, 1), defaultRows)
}

// ratingStyle maps a rating level to its display color. Low ratings stay quiet
// so medium and high ratings are the only ones that draw attention.
func ratingStyle(level change.Level) lipgloss.Style {
	switch level {
	case change.LevelMedium:
		return warnStyle
	case change.LevelHigh:
		return failStyle
	default:
		return subtleStyle
	}
}

// ratingBadge renders one complexity or risk badge ("c:med", "r:high"), colored
// by level.
func ratingBadge(prefix string, level change.Level) string {
	badge := level.Badge()
	if badge == "" {
		return ""
	}
	return ratingStyle(level).Render(prefix + ":" + badge)
}

// ratingBadges renders compact complexity and risk badges (e.g. "c:med r:high").
func ratingBadges(r change.Ratings) string {
	var parts []string
	if b := ratingBadge("c", r.Complexity); b != "" {
		parts = append(parts, b)
	}
	if b := ratingBadge("r", r.Risk); b != "" {
		parts = append(parts, b)
	}
	return strings.Join(parts, " ")
}

// renderPhaseRatingLine draws one `Complexity: <level> — <reason>` or
// `Risk: <level> — <reason>` line in the detail pane when the axis is set.
func renderPhaseRatingLine(b *strings.Builder, label string, level change.Level, reason string, width int) {
	if level == "" {
		return
	}
	levelStyled := ratingStyle(level).Render(string(level))
	line := subtleStyle.Render("  "+label+": ") + levelStyled
	if trimmed := trimRatingReason(reason); trimmed != "" {
		line += subtleStyle.Render(" — " + trimmed)
	}
	b.WriteString(fit(line, width))
	b.WriteByte('\n')
}

// trimRatingReason strips the parentheses a ratings line keeps around its
// reason, and any surrounding whitespace.
func trimRatingReason(reason string) string {
	reason = strings.TrimSpace(reason)
	reason = strings.TrimPrefix(reason, "(")
	reason = strings.TrimSuffix(reason, ")")
	return strings.TrimSpace(reason)
}

// phasePills names who builds a phase and when it is reviewed:
// "build claude · Sonnet · final review" or
// "build claude · Sonnet · review claude · Opus per phase". A change-cadence
// phase hides its own reviewers because they never run; the review label names
// the final gate instead. A phase or task cadence with no reviewers reviews
// nothing, so it warns instead of naming a review.
func (f *roleForm) phasePills(lineup orchestrate.PhaseLineup) string {
	if lineup.Worker.Harness == "" {
		return ""
	}
	changeCadence := lineup.Cadence == "" || lineup.Cadence == config.CadenceChange
	label := orchestrate.ReviewLabel(lineup.Cadence, f.hasFinalReviewers())
	review := label
	style := subtleStyle
	switch {
	case changeCadence:
		if !f.hasFinalReviewers() {
			style = warnStyle
		}
	case len(lineup.Reviewers) == 0:
		review = "no review"
		style = warnStyle
	default:
		review = labeledReview(label, f.rolePills(lineup.Reviewers))
	}
	if note := cadenceSuggestionNote(lineup); note != "" {
		review += " · " + note
	}
	return f.lineupPills(lineup, "build", review, style)
}

// cadenceSuggestionNote words a suggested cadence's source and reason, so a
// person can see why the screen picked it.
func cadenceSuggestionNote(lineup orchestrate.PhaseLineup) string {
	if lineup.CadenceSource != "suggested" || lineup.CadenceReason == "" {
		return ""
	}
	return "suggested · " + lineup.CadenceReason
}

// finalPills names the final gate's worker and reviewers:
// "fix claude · Opus · review opencode · GLM". An empty reviewer list warns
// instead.
func (f *roleForm) finalPills() string {
	if f.finalRoles.Worker.Harness == "" {
		return ""
	}
	if len(f.finalRoles.Reviewers) == 0 {
		return f.lineupPills(orchestrate.PhaseLineup{Worker: f.finalRoles.Worker}, "fix", "no review", warnStyle)
	}
	return f.lineupPills(orchestrate.PhaseLineup{Worker: f.finalRoles.Worker}, "fix",
		"review "+f.rolePills(f.finalRoles.Reviewers), subtleStyle)
}

// lineupPills renders a lineup's worker and its review segment as labeled
// pills: "build claude · Sonnet · review claude · Opus per phase". The caller
// supplies the review text, so a change-cadence row can name the final review
// instead of showing reviewers that never run.
func (f *roleForm) lineupPills(
	lineup orchestrate.PhaseLineup,
	workerLabel, review string,
	reviewStyle lipgloss.Style,
) string {
	worker := labelStyle.Render(workerLabel) + " " + f.rolePills([]orchestrate.Role{lineup.Worker})
	if review == "" {
		return worker
	}
	return worker + subtleStyle.Render(" · ") + reviewStyle.Render(review)
}

// labeledReview puts a lineup's reviewer pills inside its review label:
// "review per phase" becomes "review [top] per phase". It keeps the words from
// ReviewLabel so the start screen never grows a second string table.
func labeledReview(label, pills string) string {
	if pills == "" {
		return label
	}
	head, tail, ok := strings.Cut(label, " ")
	if !ok {
		return label + " " + pills
	}
	return head + " " + pills + " " + tail
}

// renderRowBlock draws one phase or final gate row as a title line with its
// rating badges, a metadata line, a line of labeled pills, and an optional note.
// The final gate row has no metadata line, so its pills take that place. The
// struct keeps the many strings named so a caller cannot swap two silently.
func (f *roleForm) renderRowBlock(b *strings.Builder, width int, row rowBlock) {
	focused := f.focus == focusPhases
	marker := selectionMarker(row.selected, focused)
	room := max(width-2, 8)
	tagText := row.ratings.Badges()
	if tagText != "" {
		room = max(room-len(tagText)-2, 8)
	}
	titleLine := marker + fit(row.title, room)
	if rendered := ratingBadges(row.ratings); rendered != "" {
		titleLine += "  " + rendered
	}
	b.WriteString(selectionStyle(row.selected, focused).Render(titleLine))
	b.WriteByte('\n')

	meta := row.meta
	if row.profile != "" {
		meta = withMeta(meta, "from "+row.profile)
	} else if row.prefilled != "" {
		meta = withMeta(meta, "edited")
	}
	if meta != "" {
		b.WriteString(fit(subtleStyle.Render("  "+meta), width))
		b.WriteByte('\n')
	}
	if row.pills != "" {
		b.WriteString(fit("  "+row.pills, width))
		b.WriteByte('\n')
	}
	if row.note != "" {
		b.WriteString(fit(subtleStyle.Render("  "+row.note), width))
		b.WriteByte('\n')
	}
}

// rowBlock is one phase or final gate row. Each call names its fields so a
// swapped argument cannot compile silently.
type rowBlock struct {
	title     string
	meta      string
	pills     string
	note      string
	profile   string
	prefilled string
	ratings   change.Ratings
	selected  bool
}

// withMeta adds one metadata part with the shared separator.
func withMeta(meta, part string) string {
	if part == "" {
		return meta
	}
	if meta == "" {
		return part
	}
	return meta + subtleStyle.Render("  ·  ") + part
}

// groupSuffix marks a phase that shares a parallel group.
func groupSuffix(group string) string {
	if group == "" {
		return ""
	}
	return "  ∥ " + group
}

// pairRecord is the pair the selected choice carries, including any run-wide
// edit. A resume keeps its saved roster and has no pair line.
func (f *roleForm) pairRecord() *orchestrate.PairRecord {
	if f.draft == nil {
		return nil
	}
	return f.draft.Pair()
}

// pairLine is the header's whole-run pair: its configured name, where it came
// from, its worker and reviewers, and the reason a suggestion ranked it.
func (f *roleForm) pairLine(width int) string {
	pair := f.pairRecord()
	if pair == nil {
		return ""
	}
	line := labelStyle.Render("Pair: ")
	head := make([]string, 0, 2)
	if name := strings.TrimSpace(pair.Name); name != "" {
		head = append(head, valueStyle.Render(name))
	}
	if source := orchestrate.PairSourceLabel(pair.Source); source != "" {
		head = append(head, subtleStyle.Render(source))
	}
	line += strings.Join(head, subtleStyle.Render(" · "))
	if worker := f.rolePills([]orchestrate.Role{pair.Worker}); worker != "" {
		line += subtleStyle.Render(" · build ") + worker
	}
	if reviewers := f.rolePills(pair.Reviewers); reviewers != "" {
		line += subtleStyle.Render(" · review ") + reviewers
	} else {
		line += subtleStyle.Render(" · no reviewer")
	}
	if reason := strings.TrimSpace(pair.Reason); reason != "" {
		line += subtleStyle.Render(" · " + reason)
	}
	return fit(line, max(width-2, 20))
}

// pairWarnings are the non-blocking notes about the selected pair. They are
// derived on every render, so an edit redraws them and nothing needs dismissing.
func (f *roleForm) pairWarnings() []orchestrate.Warning {
	pair := f.pairRecord()
	if pair == nil {
		return nil
	}
	risk := ""
	if f.opts.brief != nil {
		risk = string(f.opts.brief.Ratings.Risk)
	}
	return orchestrate.PairWarnings(f.opts.catalog, orchestrate.Pair{
		Worker:    pair.Worker,
		Reviewers: pair.Reviewers,
	}, risk)
}

// reviewLine is the header's review plan: where the run reviews, and with
// which agent when one lineup covers every phase.
func (f *roleForm) reviewLine() string {
	roster := f.activeRoster()
	plan := orchestrate.PlanReview(f.defaultCadence(), roster, f.final)
	if plan.None() {
		return warnStyle.Render("Review: none · verify only")
	}
	segments := make([]string, 0, 3)
	if len(plan.Phases) > 0 {
		segments = append(segments, reviewSegment(plan.Phases, plan.Total, "phase"))
	}
	if len(plan.Tasks) > 0 {
		segments = append(segments, reviewSegment(plan.Tasks, plan.Total, "task"))
	}
	pill := ""
	switch {
	case plan.Final && len(segments) == 0:
		segments = append(segments, "once, at the final gate")
		pill = f.rolePills(f.final.Reviewers)
	case plan.Final:
		segments = append(segments, "final gate reviews all")
	case len(plan.Tasks) == 0:
		pill = f.rolePills(reviewersForPhase(roster, plan.Phases[0]))
	case len(plan.Phases) == 0:
		pill = f.rolePills(reviewersForPhase(roster, plan.Tasks[0]))
	}
	line := labelStyle.Render("Review: ") + valueStyle.Render(strings.Join(segments, " · "))
	if pill != "" {
		line += subtleStyle.Render(" · ") + pill
	}
	return line
}

// reviewSegment names a set of phases and when they review.
func reviewSegment(phases []int, total int, unit string) string {
	if total > 0 && len(phases) == total {
		return "after every " + unit
	}
	noun := "phases"
	if len(phases) == 1 {
		noun = "phase"
	}
	return noun + " " + phaseRanges(phases) + " per " + unit
}

// phaseRanges joins phase numbers, folding runs into ranges: "2–3, 5".
func phaseRanges(phases []int) string {
	parts := make([]string, 0, len(phases))
	for i := 0; i < len(phases); {
		j := i
		for j+1 < len(phases) && phases[j+1] == phases[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d–%d", phases[i], phases[j]))
		} else {
			parts = append(parts, strconv.Itoa(phases[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// reviewersForPhase returns a phase's planned reviewers.
func reviewersForPhase(roster []orchestrate.PhaseLineup, phase int) []orchestrate.Role {
	lineup, ok := orchestrate.FindLineup(roster, phase)
	if !ok {
		return nil
	}
	return lineup.Reviewers
}

// rolePills summarizes roles with the same concrete identity a role card uses.
func (f *roleForm) rolePills(roles []orchestrate.Role) string {
	parts := make([]string, 0, len(roles))
	for _, role := range roles {
		if role.IsZero() {
			continue
		}
		parts = append(parts, styledRoleLabel(role, f.opts.catalog))
	}
	return strings.Join(parts, subtleStyle.Render(" + "))
}

// phaseCounts returns a phase's task progress.
func phaseCounts(phase change.Phase) (done, total int) {
	total = len(phase.Tasks)
	for _, task := range phase.Tasks {
		if task.Done {
			done++
		}
	}
	return done, total
}

// planWindow keeps a long phase from pushing the lineup off screen. It shows
// a window around the next task and leaves a note for the rest.
func planWindow(tasks []change.Task, nextLine int) (start, end int) {
	const maxTasks = 12
	if len(tasks) <= maxTasks {
		return 0, len(tasks)
	}
	next := 0
	for i, task := range tasks {
		if task.Line == nextLine {
			next = i
			break
		}
	}
	start = max(next-2, 0)
	if start+maxTasks > len(tasks) {
		start = len(tasks) - maxTasks
	}
	return start, start + maxTasks
}

// nonEmptyLines drops blank lines so a handoff preview stays compact.
func nonEmptyLines(body string) []string {
	var lines []string
	for line := range strings.SplitSeq(strings.TrimSpace(body), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// hint renders one key and its action.
func hint(key, action string) string {
	return hintKeyStyle.Render(key) + hintStyle.Render(" "+action)
}

// roleEditor edits one role's harness and exact model.
type roleEditor struct {
	catalog Catalog
	target  int
	// targetLabel names the phase, gate, or run-wide slot this picker edits.
	targetLabel string
	role        orchestrate.Role
	harnesses   []HarnessChoice
	harness     int
	models      []ModelChoice
	model       int
	focus       int // 0 harness, 1 model
	custom      bool
	input       textinput.Model
	width       int
	height      int
	done        bool
	canceled    bool
	// warning explains a mixed run lineup before a person confirms an edit.
	warning string
}

// newRoleEditor opens the editor on a role.
func newRoleEditor(catalog Catalog, role orchestrate.Role, target, width int) *roleEditor {
	editor := &roleEditor{
		catalog:   catalog,
		target:    target,
		role:      role,
		harnesses: append([]HarnessChoice(nil), catalog.Harnesses...),
	}
	if len(editor.harnesses) == 0 {
		editor.harnesses = []HarnessChoice{{Name: "claude"}}
	}
	if role.Harness != "" {
		found := false
		for _, choice := range editor.harnesses {
			if choice.Name == role.Harness {
				found = true
				break
			}
		}
		if !found {
			// A saved agent the catalog does not list stays selectable and
			// stays the row's default instead of being swapped out.
			editor.harnesses = append([]HarnessChoice{{Name: role.Harness}}, editor.harnesses...)
		}
	}
	for i, choice := range editor.harnesses {
		if choice.Name == role.Harness {
			editor.harness = i
			break
		}
	}
	input := textinput.New()
	input.Placeholder = "exact model id"
	input.CharLimit = 120
	input.Prompt = "  "
	editor.input = input
	editor.rebuildModels()
	editor.setSize(width, 0)
	return editor
}

// rebuildModels lists the default, configured models, and a custom entry for
// the selected harness.
func (e *roleEditor) rebuildModels() {
	choice := e.harnesses[e.harness]
	e.models = []ModelChoice{{Label: "(harness default)"}}
	e.models = append(e.models, choice.Models...)
	e.models = append(e.models, ModelChoice{Label: "custom model…", Model: "custom"})
	e.model = 0
	for i, model := range choice.Models {
		if e.role.Model != "" && model.Model == e.role.Model {
			e.model = i + 1
		}
		if e.role.Model == "" && e.role.Tier != "" && model.Tier == e.role.Tier {
			e.model = i + 1
		}
	}
	if e.role.Model != "" && !e.hasModel(e.role.Model) {
		e.model = len(e.models) - 1
		e.custom = true
		e.input.SetValue(e.role.Model)
		e.input.Focus()
	}
}

// modelChoiceLabel renders one menu row's model name. The catalog names the
// model when the attached price or quality source did not. The provider lives in
// its own column, so the name carries no provider tag.
func (e *roleEditor) modelChoiceLabel(choice ModelChoice) string {
	if choice.Model == "" || choice.Model == "custom" {
		return choice.Label
	}
	name := choice.Name
	if name == "" {
		name = e.catalog.NameFor(e.harnesses[e.harness].Name, choice.Model)
	}
	label := styledModelName(choice.Model, name)
	if parseModelID(choice.Model).Kind == "routers" {
		label += " " + kindTag("router")
	}
	return label
}

// modelChoiceCompactLabel is the narrow fallback: provider and model together
// in the single name column.
func (e *roleEditor) modelChoiceCompactLabel(choice ModelChoice) string {
	if choice.Model == "" || choice.Model == "custom" {
		return choice.Label
	}
	name := choice.Name
	if name == "" {
		name = e.catalog.NameFor(e.harnesses[e.harness].Name, choice.Model)
	}
	return styledModelNamed(choice.Model, name)
}

// modelTableWidths are the aligned model picker columns. ok is false when the
// model name would be too narrow to read, so the picker uses its compact row.
type modelTableWidths struct {
	model    int
	provider int
	cost     int
	iq       int
	speed    int
	ok       bool
}

// modelPickerWidths splits the editor width across the model table. The four
// stat columns keep fixed widths so every row lines up.
func modelPickerWidths(total int) modelTableWidths {
	const (
		markerWidth  = 2
		columnGap    = 2
		providerCol  = 14
		costCol      = 16
		iqCol        = 8
		speedCol     = 9
		fixedColumns = providerCol + costCol + iqCol + speedCol + 4*columnGap
	)
	modelWidth := total - markerWidth - fixedColumns
	return modelTableWidths{
		model:    modelWidth,
		provider: providerCol,
		cost:     costCol,
		iq:       iqCol,
		speed:    speedCol,
		ok:       modelWidth >= 12,
	}
}

// pickerCells is one model's table cells: name, provider, cost, IQ, and speed.
func (e *roleEditor) pickerCells(choice ModelChoice) (label, provider, cost, iq, speed string) {
	label = e.modelChoiceLabel(choice)
	modelID := choice.Model
	price := choice.Price
	score := choice.Quality
	if choice.Model == "custom" && e.role.Model != "" && !e.hasModel(e.role.Model) {
		modelID = e.role.Model
		label = "custom model…  " + styledModelName(
			modelID,
			e.catalog.NameFor(e.harnesses[e.harness].Name, modelID),
		)
		if priced, ok := e.catalog.PriceFor(e.role); ok {
			price = &priced
		}
		if scored, ok := e.catalog.QualityFor(e.role); ok {
			score = &scored
		}
	}
	provider = modelProvider(modelID)
	switch {
	case price != nil:
		cost = price.Compact()
	case score != nil && score.Price != nil:
		cost = score.Price.Compact()
	}
	if score != nil {
		iq = score.IntelligenceLabel()
		speed = score.SpeedLabel()
	}
	return label, provider, cost, iq, speed
}

// modelTableHeader labels the aligned model picker columns.
func (e *roleEditor) modelTableHeader(widths modelTableWidths) string {
	modelLabel := e.columnLabel("MODEL", e.focus == 1)
	return "  " + strings.Join([]string{
		padCell(modelLabel, widths.model),
		padCell(labelStyle.Render("PROVIDER"), widths.provider),
		padCell(labelStyle.Render("COST (in/out)"), widths.cost),
		padCell(labelStyle.Render("IQ"), widths.iq),
		padCell(labelStyle.Render("SPEED"), widths.speed),
	}, "  ")
}

// modelTableRow renders one model across the aligned columns.
func (e *roleEditor) modelTableRow(
	choice ModelChoice,
	selected bool,
	widths modelTableWidths,
) string {
	label, provider, cost, iq, speed := e.pickerCells(choice)
	marker := "  "
	if selected {
		marker = "▸ "
	}
	nameStyle := subtleStyle
	switch {
	case selected:
		nameStyle = selectedStyle
	case e.focus == 1:
		nameStyle = valueStyle
	}
	return marker + strings.Join([]string{
		padCell(nameStyle.Render(fit(label, widths.model)), widths.model),
		padCell(subtleStyle.Render(fit(provider, widths.provider)), widths.provider),
		padCell(subtleStyle.Render(fit(cost, widths.cost)), widths.cost),
		padCell(subtleStyle.Render(fit(iq, widths.iq)), widths.iq),
		padCell(subtleStyle.Render(fit(speed, widths.speed)), widths.speed),
	}, "  ")
}

// hasModel reports whether a model id is in the configured list.
func (e *roleEditor) hasModel(model string) bool {
	for _, choice := range e.harnesses[e.harness].Models {
		if choice.Model == model {
			return true
		}
	}
	return false
}

// setSize keeps the lists and the custom input inside the frame.
func (e *roleEditor) setSize(width, height int) {
	e.width = width
	e.height = height
	e.input.SetWidth(max(width-8, 20))
}

// listRows is how many model rows fit without pushing the hints off screen.
// A zero height means the editor has not seen a window size yet, so it uses a
// conservative default.
func (e *roleEditor) listRows() int {
	if e.height <= 0 {
		return 12
	}
	rows := e.height - 14 - min(len(e.harnesses), 6)
	if e.custom {
		rows -= 4
	}
	return min(max(rows, 4), 24)
}

// harnessRows caps the short harness column so the model list keeps most of the
// screen.
func (e *roleEditor) harnessRows() int {
	return min(max(e.listRows()/2, 3), 6)
}

// selectedChoice returns the model under the cursor when it is a real model.
func (e *roleEditor) selectedChoice() (ModelChoice, bool) {
	if e.custom || len(e.models) == 0 || e.model < 0 || e.model >= len(e.models) {
		return ModelChoice{}, false
	}
	choice := e.models[e.model]
	if choice.Model == "" || choice.Model == "custom" {
		return ModelChoice{}, false
	}
	return choice, true
}

// exactID is the full id behind the cursor, so a shortened label never hides
// what will be passed to the harness.
func (e *roleEditor) exactID() string {
	if e.custom {
		return strings.TrimSpace(e.input.Value())
	}
	choice, ok := e.selectedChoice()
	if !ok {
		return ""
	}
	return choice.Model
}

// windowRange shows rows items and keeps the cursor visible. It centers the
// cursor when the list is long enough, and pins the window at either end.
func windowRange(total, cursor, rows int) (start, end int) {
	if rows < 1 || total == 0 {
		return 0, 0
	}
	if total <= rows {
		return 0, total
	}
	start = min(max(cursor-rows/2, 0), total-rows)
	return start, start + rows
}

// replaceCatalog refreshes the lists without closing the editor. It keeps the
// selected harness and any typed custom model.
func (e *roleEditor) replaceCatalog(catalog Catalog) {
	name := ""
	if len(e.harnesses) > 0 {
		name = e.harnesses[e.harness].Name
	}
	typed := e.input.Value()
	wasCustom := e.custom

	e.catalog = catalog
	e.harnesses = append([]HarnessChoice(nil), catalog.Harnesses...)
	if len(e.harnesses) == 0 {
		e.harnesses = []HarnessChoice{{Name: "claude"}}
	}
	if name != "" {
		found := false
		for _, choice := range e.harnesses {
			if choice.Name == name {
				found = true
				break
			}
		}
		if !found {
			e.harnesses = append([]HarnessChoice{{Name: name}}, e.harnesses...)
		}
	}
	e.harness = 0
	for i, choice := range e.harnesses {
		if choice.Name == name {
			e.harness = i
			break
		}
	}
	e.rebuildModels()
	if wasCustom {
		e.custom = true
		e.model = len(e.models) - 1
		e.input.SetValue(typed)
		e.input.Focus()
	}
}

// harnessLabel marks a harness whose binary discovery did not find.
func harnessLabel(choice HarnessChoice) string {
	label := styledHarness(choice.Name)
	if choice.Missing() {
		label += subtleStyle.Render(" (not installed)")
	}
	return label
}

// Update handles navigation and the custom model input.
func (e *roleEditor) Update(msg tea.Msg) tea.Cmd {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		e.setSize(size.Width, size.Height)
		return nil
	}
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		if e.custom {
			var cmd tea.Cmd
			e.input, cmd = e.input.Update(msg)
			return cmd
		}
		return nil
	}

	if e.custom {
		switch key.String() {
		case "enter":
			model := strings.TrimSpace(e.input.Value())
			if model == "" {
				return nil
			}
			e.role = orchestrate.Role{Harness: e.harnesses[e.harness].Name, Model: model}
			e.done = true
		case "esc":
			e.custom = false
			e.input.Blur()
		default:
			var cmd tea.Cmd
			e.input, cmd = e.input.Update(key)
			return cmd
		}
		return nil
	}

	switch key.String() {
	case "esc", "q":
		e.canceled = true
		e.done = true
	case "tab":
		e.focus = 1 - e.focus
	case "up", "k":
		e.move(-1)
	case "down", "j":
		e.move(1)
	case "pgup", "ctrl+b":
		e.move(-e.listRows())
	case "pgdown", "ctrl+f":
		e.move(e.listRows())
	case "home", "g":
		if e.focus == 0 {
			e.selectHarness(0)
		} else {
			e.model = 0
		}
	case "end", "G":
		if e.focus == 0 {
			e.selectHarness(len(e.harnesses) - 1)
		} else if len(e.models) > 0 {
			e.model = len(e.models) - 1
		}
	case "enter":
		if e.focus == 0 {
			e.focus = 1
			return nil
		}
		selected := e.models[e.model]
		if selected.Model == "custom" {
			e.custom = true
			e.input.Focus()
			return textinput.Blink
		}
		e.role = roleFromChoice(e.harnesses[e.harness].Name, selected)
		e.done = true
	case "c":
		e.custom = true
		e.input.Focus()
		return textinput.Blink
	}
	return nil
}

// move changes the focused column's selection. It clamps instead of wrapping so
// a long list does not jump from the bottom back to the top.
func (e *roleEditor) move(delta int) {
	if e.focus == 0 {
		e.selectHarness(e.harness + delta)
		return
	}
	if len(e.models) == 0 {
		return
	}
	e.model = min(max(e.model+delta, 0), len(e.models)-1)
}

// selectHarness changes the harness and resets the model column.
func (e *roleEditor) selectHarness(index int) {
	if len(e.harnesses) == 0 {
		return
	}
	index = min(max(index, 0), len(e.harnesses)-1)
	if index == e.harness {
		return
	}
	e.harness = index
	e.role = orchestrate.Role{Harness: e.harnesses[e.harness].Name}
	e.custom = false
	e.input.Blur()
	e.input.SetValue("")
	e.rebuildModels()
}

// View renders the harness and model lists as one aligned model picker.
func (e *roleEditor) View(width int) string {
	if width < 40 {
		width = 40
	}
	var b strings.Builder
	b.WriteString(titleStyle.Render("Select " + e.heading()))
	b.WriteByte('\n')
	b.WriteString(subtleStyle.Render("Tab switches columns · enter chooses · esc back"))
	b.WriteString("\n\n")
	if e.warning != "" {
		b.WriteString(warnStyle.Render(fit(e.warning, width)))
		b.WriteString("\n\n")
	}

	harnessLines := make([]string, 0, len(e.harnesses))
	start, end := windowRange(len(e.harnesses), e.harness, e.harnessRows())
	if start > 0 {
		harnessLines = append(harnessLines, subtleStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		harnessLines = append(
			harnessLines,
			e.row(i == e.harness, fit(harnessLabel(e.harnesses[i]), width-4), e.focus == 0),
		)
	}
	if end < len(e.harnesses) {
		harnessLines = append(
			harnessLines,
			subtleStyle.Render(fmt.Sprintf("  ↓ %d more", len(e.harnesses)-end)),
		)
	}
	b.WriteString(e.columnLabel("HARNESS", e.focus == 0))
	b.WriteByte('\n')
	b.WriteString(strings.Join(harnessLines, "\n"))
	b.WriteByte('\n')
	b.WriteByte('\n')

	modelLines := make([]string, 0, len(e.models))
	start, end = windowRange(len(e.models), e.model, e.listRows())
	widths := modelPickerWidths(width)
	showQuality := e.catalog.HasQuality()
	showPrice := e.catalog.HasPrices()
	if start > 0 {
		modelLines = append(modelLines, subtleStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		choice := e.models[i]
		if widths.ok {
			modelLines = append(modelLines, e.modelTableRow(choice, i == e.model, widths))
			continue
		}
		modelLines = append(
			modelLines,
			e.row(
				i == e.model,
				modelRowLabel(
					e.modelChoiceCompactLabel(choice),
					choice.Price, choice.Quality, width-4, showQuality, showPrice,
				),
				e.focus == 1,
			),
		)
	}
	if end < len(e.models) {
		modelLines = append(
			modelLines,
			subtleStyle.Render(fmt.Sprintf("  ↓ %d more", len(e.models)-end)),
		)
	}
	if widths.ok {
		b.WriteString(e.modelTableHeader(widths))
	} else {
		b.WriteString(e.columnLabel("MODEL", e.focus == 1))
	}
	b.WriteByte('\n')
	b.WriteString(strings.Join(modelLines, "\n"))
	b.WriteByte('\n')
	if choice, ok := e.selectedChoice(); ok {
		b.WriteString(subtleStyle.Render("  id " + fit(choice.Model, width-6)))
		b.WriteByte('\n')
		switch {
		case choice.Price != nil:
			b.WriteString(subtleStyle.Render("  " + fit(choice.Price.Detail(), width-4)))
			b.WriteByte('\n')
		case choice.Quality != nil && choice.Quality.Price != nil:
			b.WriteString(subtleStyle.Render(
				"  Artificial Analysis list price " + fit(choice.Quality.Price.Detail(), width-34),
			))
			b.WriteByte('\n')
		case e.catalog.HasPrices():
			b.WriteString(subtleStyle.Render("  price unavailable"))
			b.WriteByte('\n')
		}
		e.renderQuality(&b, choice.Quality, width)
	} else if id := e.exactID(); id != "" {
		b.WriteString(subtleStyle.Render("  id " + fit(id, width-6)))
		b.WriteByte('\n')
	}

	if e.custom {
		b.WriteByte('\n')
		b.WriteString(e.columnLabel("Exact model id", true))
		b.WriteByte('\n')
		b.WriteString(e.input.View())
		b.WriteByte('\n')
		b.WriteString(subtleStyle.Render("enter applies · esc returns to the list"))
		b.WriteByte('\n')
	}

	if e.catalog.HasQuality() {
		if choice, ok := e.selectedChoice(); !ok || choice.Quality == nil {
			b.WriteByte('\n')
			b.WriteString(subtleStyle.Render("  " + fit(quality.Attribution, width-4)))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	b.WriteString(renderFooterHints([]KeyHelp{
		{Key: "↑/↓", Action: "move"},
		{Key: "pgup/pgdn", Action: "page"},
		{Key: "tab", Action: "switch column"},
		{Key: "enter", Action: "choose"},
		{Key: "c", Action: "custom model"},
		{Key: "esc", Action: "back"},
	}, width))
	b.WriteByte('\n')
	return b.String()
}

// heading names the slot the picker edits.
func (e *roleEditor) heading() string {
	if e.targetLabel != "" {
		return e.targetLabel
	}
	if e.target > 0 {
		return fmt.Sprintf("Reviewer %d", e.target)
	}
	return "Worker"
}

// renderQuality draws the selected model's Artificial Analysis data. It says
// so when the source is on but the model has no safe match.
func (e *roleEditor) renderQuality(b *strings.Builder, score *quality.Score, width int) {
	if score == nil {
		if e.catalog.HasQuality() {
			b.WriteString(subtleStyle.Render("  Artificial Analysis: no confident match"))
			b.WriteByte('\n')
		}
		return
	}
	if detail := score.Detail(); detail != "" {
		b.WriteString(subtleStyle.Render("  " + fit(detail, width-4)))
		b.WriteByte('\n')
	}
	if capabilities := score.CapabilityLine(); capabilities != "" {
		b.WriteString(subtleStyle.Render(
			"  Capability indexes: " + fit(capabilities, width-24),
		))
		b.WriteByte('\n')
	}
	b.WriteString(subtleStyle.Render("  " + fit(quality.Attribution, width-4)))
	b.WriteByte('\n')
}

// columnLabel styles the focused column heading.
func (e *roleEditor) columnLabel(label string, focused bool) string {
	if focused {
		return labelStyle.Render(label)
	}
	return subtleStyle.Render(label)
}

// row renders one editor row with a selection marker.
func (e *roleEditor) row(selected bool, label string, focused bool) string {
	marker := "  "
	if selected {
		marker = "▸ "
	}
	if selected {
		return selectedStyle.Render(marker + label)
	}
	if focused {
		return valueStyle.Render(marker + label)
	}
	return subtleStyle.Render(marker + label)
}
