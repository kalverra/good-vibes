package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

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
	roster     []orchestrate.PhaseLineup
	final      *orchestrate.FinalLineup
	change     string
	mode       string
	phaseLabel string
	maxRounds  int
	teams      int
	allowKeep  bool
	// gate makes the form edit the final gate's lineup instead of a phase's.
	gate bool
	// finalVerify reports whether the gate has verify commands, so an empty
	// reviewer list can warn that nothing will run.
	finalVerify bool
	// brief and styles turn the picker into the start screen. Both are empty
	// for the per-phase picker.
	brief  *implement.Brief
	styles []StyleChoice
	style  string
	// profile is the selected profile for a start screen with profile entries.
	profile string
	// profileName is the run's chosen profile, even when the selected style
	// labels itself by effort instead of by profile.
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
	final              *orchestrate.FinalLineup
	finalRoles         orchestrate.Roles
	finalWorkerEdited  bool
	finalWorkerFromRun bool
	resultFinal        *orchestrate.FinalLineup

	width, height int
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
	if opts.plan != nil {
		opts.initial = opts.plan.Roles
		opts.roster = orchestrate.CloneLineups(opts.plan.Roster)
		opts.final = opts.plan.Final
		opts.teams = opts.plan.Teams
		opts.maxRounds = opts.plan.Roles.MaxRounds
	}
	style := 0
	if len(opts.styles) > 0 {
		style = styleIndex(opts.styles, opts.style, opts.profile)
		if opts.initial.Worker.Harness == "" {
			opts.initial = opts.styles[style].Roles
		}
	}
	if opts.maxRounds < 1 && len(opts.styles) == 0 {
		opts.maxRounds = 3
	}
	roles := opts.initial
	if len(opts.styles) == 0 || roles.MaxRounds < 1 {
		roles.MaxRounds = opts.maxRounds
	}
	if roles.MaxRounds < 1 {
		roles.MaxRounds = 3
	}
	roles.Reviewers = append([]orchestrate.Role(nil), opts.initial.Reviewers...)
	if opts.plan == nil {
		roles = normalizeRoles(roles, opts.catalog)
	}
	teams := opts.teams
	if len(opts.styles) > 0 && teams < 1 {
		teams = opts.styles[style].Teams
	}
	form := &roleForm{opts: opts, roles: roles, style: style, teams: teams}
	form.normalizeTeams()
	form.initRoster()
	form.initFinal()
	form.initScope()
	form.normalizeFocus()
	return form
}

// focusOrder lists the panes this form can show, in Tab order. The agent
// controls come first so Tab from the initial run assignment reaches the phase
// list, then the header.
func (f *roleForm) focusOrder() []formFocus {
	order := []formFocus{focusAgents}
	if f.hasMasterPane() {
		order = append(order, focusPhases)
	}
	if len(f.opts.styles) > 0 {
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

// initFinal adopts the saved final lineup on a resume, and plans one from the
// selected style and roster on a new run. A single session has no final gate.
func (f *roleForm) initFinal() {
	f.finalWorkerEdited = false
	f.finalWorkerFromRun = false
	f.final = nil
	f.finalRoles = orchestrate.Roles{}
	if len(f.opts.styles) == 0 || f.single() {
		return
	}
	if f.opts.resume != nil && f.opts.final != nil {
		final := f.opts.final.Clone()
		f.final = &final
		f.finalWorkerFromRun = f.finalWorkerMatchesLast(final.Worker)
	}
	f.recomputeFinal()
}

// finalWorkerMatchesLast reports whether a final lineup's worker is the one an
// inherited gate would carry. A resume has no separate flag for an edited
// final worker, so a matching worker is the only evidence that it still
// follows the run.
func (f *roleForm) finalWorkerMatchesLast(worker orchestrate.Role) bool {
	if worker.IsZero() {
		return false
	}
	last, ok := f.lastApplicableLineup()
	return ok && last.Worker == worker
}

// lastApplicableLineup is the lineup a resume inherits its final worker from:
// the last phase with tasks, or the last saved phase.
func (f *roleForm) lastApplicableLineup() (orchestrate.PhaseLineup, bool) {
	if f.planning {
		var last change.Phase
		found := false
		for _, phase := range f.phases {
			if len(phase.Tasks) > 0 {
				last = phase
				found = true
			}
		}
		if found {
			if lineup, ok := orchestrate.FindLineup(f.roster, last.Number); ok {
				return lineup, true
			}
		}
	}
	return orchestrate.LastLineup(f.activeRoster())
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
	if len(f.opts.styles) > 0 && !f.single() {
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
	maxRounds := f.roles.MaxRounds
	if len(f.opts.styles) == 0 || maxRounds < 1 {
		maxRounds = f.opts.maxRounds
	}
	if maxRounds < 1 {
		maxRounds = 3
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
	if f.style >= 0 && f.style < len(f.opts.styles) {
		if c := f.opts.styles[f.style].Roles.Cadence; c != "" {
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

// activeRoster is the roster the final plan sees: the edited phase lineups, or
// the current lineup when the form has no phase plan.
func (f *roleForm) activeRoster() []orchestrate.PhaseLineup {
	if f.planning {
		return f.roster
	}
	return []orchestrate.PhaseLineup{f.roles.ForPhase(1, "")}
}

// planFinal resolves the final gate for the current roster. A style without a
// planner keeps its fixed Final lineup. It is nil when the gate has nothing to
// run.
func (f *roleForm) planFinal() (*orchestrate.FinalLineup, error) {
	if f.style < 0 || f.style >= len(f.opts.styles) {
		return nil, nil
	}
	style := f.opts.styles[f.style]
	if style.FinalPlan != nil {
		return style.FinalPlan(f.activeRoster())
	}
	if style.Final != nil {
		final := style.Final.Clone()
		return &final, nil
	}
	return nil, nil
}

// recomputeFinal keeps the final gate row in step with the roster. It plans the
// row from the current phase lineups, so a change phase's reviewers also review
// the whole change. A person's edits win: a chosen worker stays, and reviewers
// they set stay even when the plan changes.
func (f *roleForm) recomputeFinal() {
	f.recomputeFinalAfterEdit(false)
}

// recomputeFinalAfterRunEdit replans the gate after a confirmed run-wide
// edit. A resumed run has no style planner, so its inherited lineup is updated
// from the roster instead.
func (f *roleForm) recomputeFinalAfterRunEdit() {
	f.recomputeFinalAfterEdit(true)
}

func (f *roleForm) recomputeFinalAfterEdit(runEdit bool) {
	if f.single() {
		f.syncFinalRoles()
		return
	}
	if f.opts.resume != nil {
		f.recomputeResumeFinal(runEdit)
		return
	}
	planned, err := f.planFinal()
	if err != nil {
		f.errMsg = err.Error()
		return
	}
	if planned == nil {
		f.final = nil
		f.finalRoles = orchestrate.Roles{}
		f.finalWorkerEdited = false
		return
	}
	final := planned.Clone()
	if f.final != nil {
		if f.final.ReviewersFrom != orchestrate.FinalReviewersFromRun {
			final.Reviewers = append([]orchestrate.Role(nil), f.final.Reviewers...)
			final.ReviewersFrom = f.final.ReviewersFrom
		}
		if f.finalWorkerEdited {
			final.Worker = f.final.Worker
			final.MaxRounds = f.final.MaxRounds
		}
	}
	f.final = &final
	f.syncFinalRoles()
}

// recomputeResumeFinal keeps a resumed gate exactly as saved until a run-wide
// edit. Then an inherited reviewer list and worker follow the roster, while an
// explicitly edited or configured lineup stays independent.
func (f *roleForm) recomputeResumeFinal(runEdit bool) {
	if runEdit && f.final != nil {
		final := f.final.Clone()
		if last, ok := f.lastApplicableLineup(); ok {
			lastRoles := last.Roles(f.currentMaxRounds())
			if final.ReviewersFrom != orchestrate.FinalReviewersFromFinal {
				final.Reviewers = append([]orchestrate.Role(nil), lastRoles.Reviewers...)
				final.ReviewersFrom = orchestrate.FinalReviewersFromRun
			}
			if f.finalWorkerFromRun && !f.finalWorkerEdited {
				final.Worker = lastRoles.Worker
			}
		}
		f.final = &final
	}
	f.syncFinalRoles()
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
	if f.planning {
		f.savePhaseEdit()
	}
	if f.reviewersHidden() && f.cursor > 0 {
		// The saved reviewers leave the cursor's path until the cadence
		// brings them back.
		f.cursor = 0
	}
	f.recomputeFinal()
	f.errMsg = ""
}

// boundary reports whether the form edits one lineup at a phase boundary. It
// has no run plan and no styles, so it also has no master pane.
func (f *roleForm) boundary() bool {
	return len(f.opts.styles) == 0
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
		maxRounds = f.roles.MaxRounds
	}
	if maxRounds < 1 {
		maxRounds = 3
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
	if f.opts.brief == nil {
		return 0
	}
	counts := make(map[string]int)
	widest := 0
	for _, phase := range f.opts.brief.Phases {
		if phase.Group == "" {
			continue
		}
		counts[phase.Group]++
		widest = max(widest, counts[phase.Group])
	}
	return widest
}

// hasTeams reports whether a phase in a parallel group is still ahead.
func (f *roleForm) hasTeams() bool {
	return f.teamLimit() > 0
}

// showTeams reports whether the team count can be changed. It needs an
// orchestrated start or resume and a phase in a parallel group.
func (f *roleForm) showTeams() bool {
	return len(f.opts.styles) > 0 && !f.single() && f.hasTeams()
}

// normalizeTeams keeps the count in the range the control offers.
func (f *roleForm) normalizeTeams() {
	if f.teams < 1 {
		f.teams = 1
	}
	if f.showTeams() {
		f.teams = min(f.teams, f.teamLimit())
	}
}

// changeTeams raises or lowers the team count without leaving its range.
func (f *roleForm) changeTeams(delta int) {
	if !f.showTeams() {
		if f.hasTeams() && len(f.opts.styles) > 0 {
			f.errMsg = "teams need an orchestrated run; press → to choose one"
		}
		return
	}
	f.teams = min(max(f.teams+delta, 1), f.teamLimit())
	f.errMsg = ""
}

// selectionTeams is the count a finished screen returns to the run.
func (f *roleForm) selectionTeams() int {
	if len(f.opts.styles) == 0 || f.single() {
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

// styleIndex finds a style by name and profile, defaulting to the first.
func styleIndex(styles []StyleChoice, name, profile string) int {
	for i, style := range styles {
		if style.Name == name && style.Profile == profile {
			return i
		}
	}
	if profile != "" {
		for i, style := range styles {
			if style.Profile == profile {
				return i
			}
		}
	}
	for i, style := range styles {
		if style.Name == name {
			return i
		}
	}
	return 0
}

// styleName is the selected run style, or the mode for a phase picker.
func (f *roleForm) styleName() string {
	if len(f.opts.styles) == 0 {
		return f.opts.mode
	}
	return f.opts.styles[f.style].Name
}

// styleProfile is the selected profile, or empty for the current config.
func (f *roleForm) styleProfile() string {
	if len(f.opts.styles) == 0 {
		return ""
	}
	return f.opts.styles[f.style].Profile
}

// styleLabel is the selected style's menu text.
func (f *roleForm) styleLabel() string {
	if len(f.opts.styles) == 0 {
		return f.opts.mode
	}
	style := f.opts.styles[f.style]
	if style.Label != "" {
		return style.Label
	}
	return style.Profile
}

// single reports whether the picker is choosing one interactive session.
func (f *roleForm) single() bool {
	return len(f.opts.styles) > 0 && f.styleName() == StyleSingle
}

// canPlan reports whether a new run can edit a lineup per phase.
func (f *roleForm) canPlan() bool {
	return f.opts.resume == nil &&
		len(f.opts.styles) > 0 &&
		f.opts.brief != nil &&
		len(f.opts.brief.Phases) > 1 &&
		!f.single()
}

// selectedStyle returns the style the form is editing.
func (f *roleForm) selectedStyle() (StyleChoice, bool) {
	if f.style < 0 || f.style >= len(f.opts.styles) {
		return StyleChoice{}, false
	}
	return f.opts.styles[f.style], true
}

// initRoster builds or adopts the per-phase lineups. A resume keeps its saved
// roster; a new run starts from the selected style's prefilled roster, then
// fills any remaining phase from its lineup.
func (f *roleForm) initRoster() {
	if f.opts.brief == nil || len(f.opts.brief.Phases) == 0 {
		return
	}
	f.planning = len(f.opts.roster) > 0 || f.canPlan()
	if !f.planning {
		return
	}
	f.phases = append([]change.Phase(nil), f.opts.brief.Phases...)
	if len(f.opts.roster) > 0 {
		f.roster = orchestrate.CloneLineups(f.opts.roster)
	} else if style, ok := f.selectedStyle(); ok {
		f.roster = orchestrate.CloneLineups(style.Roster)
	}
	inherited := f.roles
	if inherited.Cadence == "" {
		inherited.Cadence = f.defaultCadence()
	}
	for _, phase := range f.phases {
		if entry, ok := orchestrate.FindLineup(f.roster, phase.Number); ok {
			inherited = entry.Roles(f.roles.MaxRounds)
			if inherited.Cadence == "" {
				inherited.Cadence = f.defaultCadence()
			}
			continue
		}
		f.roster = append(f.roster, inherited.ForPhase(phase.Number, phase.Name))
	}
	f.phase = f.phaseIndex(f.opts.brief.Phase.Number)
	f.loadPhase()
	if f.opts.plan == nil {
		f.roles = normalizeRoles(f.roles, f.opts.catalog)
	}
	f.savePhase()
}

// rebuildRoster resets every phase to the selected style's prefilled roster,
// or to its uniform lineup when the style has none.
func (f *roleForm) rebuildRoster() {
	if f.opts.brief == nil {
		return
	}
	number := 0
	if f.planning {
		number = f.currentPhase().Number
	}
	f.phases = append([]change.Phase(nil), f.opts.brief.Phases...)
	var prefilled []orchestrate.PhaseLineup
	if style, ok := f.selectedStyle(); ok {
		prefilled = style.Roster
	}
	f.roster = nil
	for _, phase := range f.phases {
		if entry, ok := orchestrate.FindLineup(prefilled, phase.Number); ok {
			entry.PhaseName = phase.Name
			f.roster = append(f.roster, entry)
			continue
		}
		f.roster = append(f.roster, f.roles.ForPhase(phase.Number, phase.Name))
	}
	f.phase = f.phaseIndex(number)
	f.loadPhase()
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

// savePhase writes the edited lineup back to the selected phase. A new run
// keeps a prefilled row's profile until a person edits that row.
func (f *roleForm) savePhase() {
	f.storePhase(false)
}

// savePhaseEdit writes the selected phase and clears the profile that
// prefilled it.
func (f *roleForm) savePhaseEdit() {
	f.storePhase(true)
}

func (f *roleForm) storePhase(edited bool) {
	if !f.planning || f.phase < 0 || f.phase >= len(f.phases) {
		return
	}
	phase := f.phases[f.phase]
	lineup := f.roles.ForPhase(phase.Number, phase.Name)
	if !edited {
		if existing, ok := orchestrate.FindLineup(f.roster, phase.Number); ok {
			lineup.Profile = existing.Profile
		}
	}
	f.roster = orchestrate.SetLineup(f.roster, lineup)
}

// loadPhase loads the selected phase's lineup into the editor.
func (f *roleForm) loadPhase() {
	if !f.planning || f.phase < 0 || f.phase >= len(f.phases) {
		return
	}
	maxRounds := f.roles.MaxRounds
	if maxRounds < 1 {
		maxRounds = f.opts.maxRounds
	}
	if maxRounds < 1 {
		maxRounds = 3
	}
	lineup, ok := orchestrate.FindLineup(f.roster, f.phases[f.phase].Number)
	if !ok {
		return
	}
	f.roles = lineup.Roles(maxRounds)
	if f.roles.Cadence == "" {
		f.roles.Cadence = f.defaultCadence()
	}
}

// saveCurrent persists whichever lineup the editor is changing, then replans
// the final gate so its fallback reviewers follow the phase lineups. Run scope
// has no separate saved lineup, so it writes nothing without an edit.
func (f *roleForm) saveCurrent() {
	switch f.scope {
	case scopeFinal:
		f.saveFinal()
	case scopeRun:
		// The run-wide buffer is applied when a person confirms an edit.
		return
	default:
		f.savePhase()
		f.recomputeFinal()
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
		f.recomputeFinal()
	}
}

// applyRunEdit copies the run-edit buffer's agents to every phase. It preserves
// each phase's cadence and round budget, and clears the profile marker because
// the saved agents no longer match that profile.
func (f *roleForm) applyRunEdit() {
	if !f.planning {
		return
	}
	for _, phase := range f.phases {
		lineup := f.runRoles.ForPhase(phase.Number, phase.Name)
		if existing, ok := orchestrate.FindLineup(f.roster, phase.Number); ok {
			lineup.Cadence = existing.Cadence
		}
		lineup.Profile = ""
		f.roster = orchestrate.SetLineup(f.roster, lineup)
	}
	f.recomputeFinalAfterRunEdit()
	f.refreshRunMixed()
	f.loadPhase()
}

// saveFinal writes the edited final lineup back to its row.
func (f *roleForm) saveFinal() {
	if f.final == nil {
		return
	}
	f.final.Worker = f.finalRoles.Worker
	f.final.Reviewers = append([]orchestrate.Role(nil), f.finalRoles.Reviewers...)
}

// markFinalReviewersEdited records that a person set the final reviewers, so
// they no longer count as the run's fallback.
func (f *roleForm) markFinalReviewersEdited() {
	if f.scope == scopeFinal && f.final != nil {
		f.final.ReviewersFrom = orchestrate.FinalReviewersFromFinal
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
	if !f.planning || f.scope != scopePhase {
		return
	}
	f.savePhaseEdit()
	for _, phase := range f.phases {
		f.roster = orchestrate.SetLineup(f.roster, f.roles.ForPhase(phase.Number, phase.Name))
	}
	f.recomputeFinal()
	f.errMsg = ""
}

// changeStyle moves the run-style cursor and reloads that style's lineup.
func (f *roleForm) changeStyle(delta int) {
	count := len(f.opts.styles)
	if count <= 1 {
		return
	}
	f.saveCurrent()
	f.style = (f.style + delta + count) % count
	f.roles = f.opts.styles[f.style].Roles
	f.roles.Reviewers = append([]orchestrate.Role(nil), f.opts.styles[f.style].Roles.Reviewers...)
	if f.roles.MaxRounds < 1 {
		f.roles.MaxRounds = 3
	}
	if f.roles.Cadence == "" {
		f.roles.Cadence = f.defaultCadence()
	}
	f.teams = f.opts.styles[f.style].Teams
	f.normalizeTeams()
	f.finalWorkerEdited = false
	f.finalWorkerFromRun = false
	f.final = nil
	if f.opts.resume != nil && f.opts.final != nil {
		final := f.opts.final.Clone()
		f.final = &final
		f.finalWorkerFromRun = f.finalWorkerMatchesLast(final.Worker)
	}
	if f.opts.resume == nil {
		f.planning = f.canPlan()
		if f.planning {
			f.rebuildRoster()
		} else {
			f.phases = nil
			f.roster = nil
			f.resultRoster = nil
		}
	}
	f.recomputeFinal()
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
		f.roles = normalizeRoles(f.roles, f.opts.catalog)
		if f.final != nil {
			f.finalRoles = normalizeRoles(f.finalRoles, f.opts.catalog)
			f.saveFinal()
		}
	}
	if f.scope == scopePhase {
		f.savePhase()
	}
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

// handleKey moves the cursor, edits a role, or finishes the form.
func (f *roleForm) handleKey(key tea.KeyPressMsg) tea.Cmd {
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

// enter acts on the focused pane's selection.
func (f *roleForm) enter() {
	switch f.focus {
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
		case len(f.opts.styles) > 0:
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
	if f.scope == scopeRun && (f.runWorkerMixed || f.runReviewersMixed) {
		f.editor.warning = "This run uses different agents by phase. " +
			"Confirming applies this worker and reviewer list to every phase."
	}
}

// setRole writes an edited role back to its slot.
func (f *roleForm) setRole(index int, role orchestrate.Role) {
	roles := f.editingRoles()
	if index == 0 {
		roles.Worker = role
		if f.scope == scopeFinal {
			// A person's final worker choice outranks the last phase's worker.
			f.finalWorkerEdited = true
			f.finalWorkerFromRun = false
		}
	} else if index-1 < len(roles.Reviewers) {
		roles.Reviewers[index-1] = role
		f.markFinalReviewersEdited()
	}
	f.errMsg = ""
	f.saveCurrentEdit()
}

// submit validates and closes the form.
func (f *roleForm) submit() {
	f.saveCurrent()
	maxRounds := f.currentMaxRounds()
	f.roles.MaxRounds = maxRounds
	if f.planning {
		if err := orchestrate.ValidateLineups(maxRounds, f.roster); err != nil {
			f.errMsg = err.Error()
			return
		}
	}
	// The current lineup always comes from the phase about to run, even when
	// an unchanged run assignment is on screen over a mixed roster.
	result := f.roles
	if f.planning {
		number := f.currentPhase().Number
		if f.opts.brief != nil && f.opts.brief.Phase.Number > 0 {
			number = f.opts.brief.Phase.Number
		}
		if lineup, ok := orchestrate.FindLineup(f.roster, number); ok {
			result = lineup.Roles(maxRounds)
		}
	}
	result.Reviewers = append([]orchestrate.Role(nil), result.Reviewers...)
	if err := result.Validate(); err != nil {
		f.errMsg = err.Error()
		return
	}
	if f.final != nil {
		if err := f.finalRoles.Validate(); err != nil {
			f.errMsg = "final gate: " + err.Error()
			return
		}
	}
	f.result = &result
	if f.planning {
		f.resultRoster = orchestrate.CloneLineups(f.roster)
	}
	if f.final != nil {
		final := f.final.Clone()
		final.Worker = f.finalRoles.Worker
		final.Reviewers = append([]orchestrate.Role(nil), f.finalRoles.Reviewers...)
		f.resultFinal = &final
	} else {
		f.resultFinal = nil
	}
	if f.opts.plan != nil {
		plan := *f.opts.plan
		plan.Roles = result
		plan.Final = f.resultFinal
		plan.Teams = f.teams
		if f.planning {
			plan.Roster = orchestrate.CloneLineups(f.roster)
		} else {
			plan.Roster = orchestrate.CloneLineups(f.opts.plan.Roster)
		}
		f.resultPlan = &plan
	}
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
	f.footerLines = 1
	if len(f.opts.styles) > 0 {
		f.footerLines = strings.Count(f.startHints(width), "\n") + 1
	}

	var b strings.Builder
	if len(f.opts.styles) > 0 {
		b.WriteString(f.renderHeader(width))
		b.WriteString("\n\n")
		b.WriteString(f.renderTwoColumn(width))
		b.WriteString("\n")
	} else {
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
	b.WriteString("\n")
	if len(f.opts.styles) > 0 {
		b.WriteString(f.startHints(width))
		b.WriteByte('\n')
		return b.String()
	}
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

// renderBorderedPanel wraps content in a rounded border style with an embedded title.
func renderBorderedPanel(style lipgloss.Style, title, content string, width int) string {
	rendered := style.Width(width).Render(content)
	if title == "" {
		return rendered
	}
	lines := strings.Split(rendered, "\n")
	if len(lines) == 0 {
		return rendered
	}
	borderColor := style.GetBorderTopForeground()
	if borderColor == (lipgloss.NoColor{}) {
		borderColor = colorLine
	}
	top := cardTop(title, width)
	lines[0] = lipgloss.NewStyle().Foreground(borderColor).Render(top)
	return strings.Join(lines, "\n")
}

// hasMasterPane reports whether the form displays the left master pane.
func (f *roleForm) hasMasterPane() bool {
	return f.planning || f.final != nil
}

// masterPhasesCount returns current and total phase numbers for master pane titling.
func (f *roleForm) masterPhasesCount() (current, total int) {
	if len(f.phases) > 0 {
		return f.phase + 1, len(f.phases)
	}
	if f.opts.brief != nil {
		return 1, 1
	}
	return 0, 0
}

// leftPaneTitle returns the border title for the master pane.
func (f *roleForm) leftPaneTitle() string {
	current, total := f.masterPhasesCount()
	if total > 0 {
		return fmt.Sprintf("1. Phases (%d/%d)", current, total)
	}
	return "1. Phases"
}

// paneTitle is the heading for a single-lineup picker.
func (f *roleForm) paneTitle() string {
	if f.opts.gate {
		return "Final Gate Assignment"
	}
	return "Agents"
}

// rightPaneTitle returns the border title for the detail pane.
func (f *roleForm) rightPaneTitle() string {
	if f.opts.gate {
		return "Final Gate Assignment"
	}
	if f.hasMasterPane() {
		if f.scope == scopeFinal {
			return "2. Final Gate Assignment"
		}
		if f.scope == scopeRun {
			return "2. Run Assignment"
		}
		if phase := f.currentPhase(); phase.Number > 0 {
			return fmt.Sprintf("2. Phase %d Assignment", phase.Number)
		}
		return "2. Assignment"
	}
	if f.scope == scopeFinal {
		return "Final Gate Assignment"
	}
	if phase := f.currentPhase(); phase.Number > 0 {
		return fmt.Sprintf("Phase %d Assignment", phase.Number)
	}
	if f.opts.phaseLabel != "" {
		return f.opts.phaseLabel + " Assignment"
	}
	return "Assignment"
}

// paneStyle gives the focused pane an accent border and the others a muted one.
func paneStyle(focused bool) lipgloss.Style {
	if focused {
		return focusStyle
	}
	return idleStyle
}

// renderLeftPane draws the master phases and final gate panel.
func (f *roleForm) renderLeftPane(width int) string {
	var b strings.Builder
	innerWidth := max(width-4, 10)
	f.renderRoster(&b, innerWidth)
	title := f.leftPaneTitle()
	return renderBorderedPanel(paneStyle(f.focus == focusPhases), title, strings.TrimRight(b.String(), "\n"), width)
}

// renderRightPane draws the agent config and phase task preview panel.
func (f *roleForm) renderRightPane(width int) string {
	var b strings.Builder
	innerWidth := max(width-4, 10)
	f.renderAgentConfig(&b, innerWidth)
	if f.opts.brief != nil {
		b.WriteString("\n")
		b.WriteString(subtleStyle.Render(strings.Repeat("─", innerWidth)))
		b.WriteString("\n\n")
		f.renderPlan(&b, innerWidth)
	}
	title := f.rightPaneTitle()
	return renderBorderedPanel(paneStyle(f.focus == focusAgents), title, strings.TrimRight(b.String(), "\n"), width)
}

// renderTwoColumn renders the master-detail workspace: side-by-side bordered
// panels when width >= 80, or a single-column stack on narrower viewports.
func (f *roleForm) renderTwoColumn(width int) string {
	if !f.hasMasterPane() {
		return f.renderRightPane(width)
	}
	if width < 80 {
		left := f.renderLeftPane(width)
		right := f.renderRightPane(width)
		return left + "\n" + right
	}
	leftWidth := width * 38 / 100
	rightWidth := width - leftWidth - 1
	left := f.renderLeftPane(leftWidth)
	right := f.renderRightPane(rightWidth)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

// startHints renders only the keys the focused pane understands, wrapped to
// the terminal width so a longer run-scope footer stays readable.
func (f *roleForm) startHints(width int) string {
	var parts []string
	switch f.focus {
	case focusHeader:
		if len(f.opts.styles) > 1 {
			parts = append(parts, hint("←/→", "change mode"))
		}
		if f.showTeams() {
			parts = append(parts, hint("+/-", "teams"))
		}
		parts = append(parts, hint("tab", "next pane"))
	case focusPhases:
		parts = append(parts, hint("↑/↓", "select row"), hint("enter", "configure"))
		if f.scope == scopePhase {
			parts = append(parts, hint("c", "cadence"), hint("A", "all"))
		}
		parts = append(parts, hint("tab", "next pane"))
	case focusAgents:
		parts = append(parts, hint("↑/↓", "select agent"), hint("enter", "edit model"))
		if !f.single() && !f.reviewersHidden() {
			parts = append(parts, hint("a", "add reviewer"), hint("d", "delete reviewer"))
		}
		parts = append(parts, hint("tab", "next pane"), hint("esc", "back"))
	}
	startLabel := "start"
	if f.opts.resume != nil {
		startLabel = "resume"
	}
	parts = append(parts, hint("s", startLabel))
	if f.focus != focusAgents {
		parts = append(parts, hint("esc", "cancel"))
	}
	return joinHintParts(parts, width)
}

// joinHintParts separates hint parts and wraps them at the terminal width.
func joinHintParts(parts []string, width int) string {
	separator := hintStyle.Render(" · ")
	if width <= 0 {
		return strings.Join(parts, separator)
	}
	var lines []string
	line := ""
	for _, part := range parts {
		candidate := part
		if line != "" {
			candidate = line + separator + part
		}
		if line == "" || lipgloss.Width(candidate) <= width {
			line = candidate
			continue
		}
		lines = append(lines, line)
		line = part
	}
	lines = append(lines, line)
	return strings.Join(lines, "\n")
}

// renderHeader draws the top bordered container with run metadata, mode,
// max rounds, task progress, teams, and any resume info.
func (f *roleForm) renderHeader(width int) string {
	if width < 40 {
		width = 40
	}
	var items []string
	if f.opts.change != "" {
		items = append(items, labelStyle.Render("Change: ")+valueStyle.Render(f.opts.change))
	}
	if f.opts.brief != nil {
		if badge := f.opts.brief.Effort.Badge(); badge != "" {
			items = append(items, labelStyle.Render("Effort: ")+effortBadge(f.opts.brief.Effort, false))
		}
	}
	if len(f.opts.styles) > 0 {
		modeVal := f.styleLabel()
		if len(f.opts.styles) > 1 && f.opts.resume == nil {
			modeText := subtleStyle.Render("◂ ") +
				selectedStyle.Render(modeVal) +
				subtleStyle.Render(" ▸")
			items = append(items, labelStyle.Render("Mode: ")+modeText)
		} else {
			items = append(items, labelStyle.Render("Mode: ")+selectedStyle.Render(modeVal))
		}
	} else if f.opts.mode != "" {
		items = append(items, labelStyle.Render("Mode: ")+valueStyle.Render(f.opts.mode))
	}
	if f.opts.profileSource != "" {
		profile := f.opts.profileName
		if profile == "" {
			profile = f.styleProfile()
		}
		if profile != "" {
			items = append(items, labelStyle.Render("Profile: ")+valueStyle.Render(
				profile+" (from "+f.opts.profileSource+")",
			))
		}
	}

	if !f.single() && f.roles.MaxRounds > 0 {
		roundsText := labelStyle.Render("Max Rounds: ") +
			valueStyle.Render(strconv.Itoa(f.roles.MaxRounds))
		items = append(items, roundsText)
	}

	if f.opts.brief != nil {
		progress := fmt.Sprintf("%d/%d", f.opts.brief.Done, f.opts.brief.Total)
		tasksText := labelStyle.Render("Total Tasks: ") + valueStyle.Render(progress)
		items = append(items, tasksText)
	}

	if f.hasTeams() {
		teamsCount := fmt.Sprintf("%d/%d", f.teams, f.teamLimit())
		teamsText := labelStyle.Render("Teams: ") + valueStyle.Render(teamsCount)
		items = append(items, teamsText)
	}

	metaLine := strings.Join(items, subtleStyle.Render("  ·  "))
	lines := []string{metaLine}
	if !f.single() {
		lines = append(lines, f.reviewLine())
	}

	if f.opts.resume != nil {
		resume := f.opts.resume
		lines = append(lines, labelStyle.Render("Resume: ")+subtleStyle.Render(resumeSummary(resume)))
		if resume.StopReason != "" {
			lines = append(lines, labelStyle.Render("Stopped: ")+subtleStyle.Render(resume.StopReason))
		}
	}

	style := idleStyle
	if f.focus == focusHeader {
		style = focusStyle
	}
	return style.Width(width).Render(strings.Join(lines, "\n"))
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
	if f.opts.brief != nil && phase.Number == f.opts.brief.Phase.Number {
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
			title:     PhaseLabel(phase.Number, phase.Name),
			meta:      fmt.Sprintf("%d/%d tasks", done, total),
			pills:     f.phasePills(lineup),
			profile:   lineup.Profile,
			effort:    f.opts.brief.PhaseEffort(phase),
			inherited: phase.Effort == "",
			selected:  f.scope != scopeFinal,
		})
	}
	if f.final == nil {
		return
	}
	b.WriteString(subtleStyle.Render(strings.Repeat("─", width)))
	b.WriteByte('\n')
	note := ""
	if f.final.ReviewersFrom == orchestrate.FinalReviewersFromRun {
		note = "reviewers from run"
	}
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
// timing, because run scope changes agents, not cadence.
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
	switch {
	case f.runReviewersMixed:
		return worker + separator + warnStyle.Render("review mixed across phases")
	case len(f.runRoles.Reviewers) == 0:
		return worker + separator + subtleStyle.Render("no reviewers")
	default:
		return worker + separator +
			subtleStyle.Render("review "+f.rolePills(f.runRoles.Reviewers))
	}
}

// renderPhases lists every phase the run will cover in scannable three-line
// blocks: the title with its effort tag, the task badge, and the labeled pills
// that say who builds and who reviews.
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
		effort := change.Effort("")
		inherited := false
		prefilled := ""
		if f.opts.brief != nil {
			effort = f.opts.brief.PhaseEffort(phase)
			inherited = phase.Effort == "" && effort != ""
		}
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
			effort:    effort,
			inherited: inherited,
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

// effortBadge renders a rating as a short badge for the headers. An inherited
// rating is muted, and hard uses the warning tone.
func effortBadge(effort change.Effort, inherited bool) string {
	badge := effort.Badge()
	if badge == "" {
		return ""
	}
	if inherited {
		return subtleStyle.Render(badge)
	}
	if effort == change.EffortHard {
		return warnStyle.Render(badge)
	}
	return selectedStyle.Render(badge)
}

// effortTag names a rating on a phase row: "effort med", or "effort med
// (from change)" when the phase inherits the design's rating. An inherited
// rating is muted, and hard uses the warning tone.
func effortTag(effort change.Effort, inherited bool) string {
	text := effortTagText(effort, inherited)
	if text == "" {
		return ""
	}
	if inherited {
		return subtleStyle.Render(text)
	}
	if effort == change.EffortHard {
		return warnStyle.Render(text)
	}
	return selectedStyle.Render(text)
}

// effortTagText is the plain text behind effortTag, so a caller can measure it
// without counting escape codes.
func effortTagText(effort change.Effort, inherited bool) string {
	badge := effort.Badge()
	if badge == "" {
		return ""
	}
	text := "effort " + badge
	if inherited {
		text += " (from change)"
	}
	return text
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
	return f.lineupPills(lineup, "build", review, style)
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
// effort tag, a metadata line, a line of labeled pills, and an optional note.
// The final gate row has no metadata line, so its pills take that place. The
// struct keeps the many strings named so a caller cannot swap two silently.
func (f *roleForm) renderRowBlock(b *strings.Builder, width int, row rowBlock) {
	focused := f.focus == focusPhases
	marker := selectionMarker(row.selected, focused)
	room := max(width-2, 8)
	tagText := effortTagText(row.effort, row.inherited)
	if tagText != "" {
		room = max(room-len(tagText)-2, 8)
	}
	titleLine := marker + fit(row.title, room)
	if rendered := effortTag(row.effort, row.inherited); rendered != "" {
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
	effort    change.Effort
	inherited bool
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
	catalog   Catalog
	target    int
	role      orchestrate.Role
	harnesses []HarnessChoice
	harness   int
	models    []ModelChoice
	model     int
	focus     int // 0 harness, 1 model
	custom    bool
	input     textinput.Model
	width     int
	height    int
	done      bool
	canceled  bool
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

// modelChoiceLabel renders one menu row with the concrete model name. The
// catalog names the model when the attached price or quality source did not.
func (e *roleEditor) modelChoiceLabel(choice ModelChoice) string {
	if choice.Model == "" || choice.Model == "custom" {
		return choice.Label
	}
	name := choice.Name
	if name == "" {
		name = e.catalog.NameFor(e.harnesses[e.harness].Name, choice.Model)
	}
	return styledModelNamed(choice.Model, name)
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

// View renders the harness and model lists.
func (e *roleEditor) View(width int) string {
	if width < 40 {
		width = 40
	}
	var b strings.Builder
	title := "Worker"
	if e.target > 0 {
		title = fmt.Sprintf("Reviewer %d", e.target)
	}
	b.WriteString(titleStyle.Render("Edit " + title))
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
	b.WriteString(e.columnLabel("Harness", e.focus == 0))
	b.WriteByte('\n')
	b.WriteString(strings.Join(harnessLines, "\n"))
	b.WriteByte('\n')
	b.WriteByte('\n')

	modelLines := make([]string, 0, len(e.models))
	start, end = windowRange(len(e.models), e.model, e.listRows())
	showQuality := e.catalog.HasQuality()
	showPrice := e.catalog.HasPrices()
	if start > 0 {
		modelLines = append(modelLines, subtleStyle.Render(fmt.Sprintf("  ↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		choice := e.models[i]
		label := e.modelChoiceLabel(choice)
		if choice.Model == "custom" && e.role.Model != "" && !e.hasModel(e.role.Model) {
			label = "custom model…  " + styledModelNamed(
				e.role.Model,
				e.catalog.NameFor(e.harnesses[e.harness].Name, e.role.Model),
			)
		}
		modelLines = append(
			modelLines,
			e.row(
				i == e.model,
				modelRowLabel(label, choice.Price, choice.Quality, width-4, showQuality, showPrice),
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
	b.WriteString(e.columnLabel("Model", e.focus == 1))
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
	b.WriteString(hint("↑/↓", "move"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("pgup/pgdn", "page"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("tab", "switch column"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("enter", "choose"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("c", "custom model"))
	b.WriteString(hintStyle.Render("  ·  "))
	b.WriteString(hint("esc", "back"))
	b.WriteByte('\n')
	return b.String()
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
