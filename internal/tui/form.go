package tui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/quality"
	"github.com/kalverra/good-vibes/internal/runview"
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

// assignmentScope is which part of the run the lineup editor changes: every
// phase, one selected phase, or the final gate. It is one state so the form
// cannot show a mix such as final editing plus a selected phase.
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
		form.fillPairGaps()
		if form.planning && opts.brief != nil {
			form.phase = form.phaseIndex(opts.brief.Phase.Number)
		}
		form.roles = d.Lineup(form.currentPhase().Number)
		form.syncNormalizedRoles()
		form.initScope()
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

// initScope picks the assignment the screen opens on. A multi-phase plan opens
// on the run, so the common case needs no navigation. A one-phase orchestrated
// run shows the same controls without a phase table.
func (f *roleForm) initScope() {
	if f.opts.resume != nil && f.opts.resume.Stage == StageFinalGate && f.final != nil {
		f.scope = scopeFinal
		return
	}
	if f.hasRunScope() {
		f.scope = scopeRun
		f.loadRun()
		return
	}
	f.scope = scopePhase
}

// normalizeScope keeps the active assignment valid after a style or roster
// change. A vanished run plan falls back to one phase, and a removed final gate
// returns to the run or phase.
func (f *roleForm) normalizeScope() {
	if f.scope == scopeRun && !f.hasRunScope() {
		f.scope = scopePhase
	}
	if f.scope == scopeFinal && f.final == nil {
		if f.hasRunScope() {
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

// loadRun snapshots the effective run-wide lineup. It resolves empty phase
// roles from the run's pair or selected style, so a Pair preset never leaves
// the worker or reviewer rows blank. The snapshot is a display and editing aid,
// not the saved plan.
func (f *roleForm) loadRun() {
	maxRounds := f.currentMaxRounds()
	roles := f.effectiveRunRoles()
	roles.Reviewers = append([]orchestrate.Role(nil), roles.Reviewers...)
	if roles.Cadence == "" {
		roles.Cadence = f.defaultCadence()
	}
	roles.MaxRounds = maxRounds
	f.runRoles = roles
	f.refreshRunMixed()
}

// effectiveRunRoles is the run-wide lineup the Launchpad displays and a
// run-wide edit starts from. It resolves every phase's saved lineup with the
// run's pair, then takes the first worker and the first reviewer list a phase
// carries. A mixed roster whose first phase defers its review to the final gate
// therefore still names the agents the later phases review with.
func (f *roleForm) effectiveRunRoles() orchestrate.Roles {
	roles := f.roles
	if !f.planning {
		return f.resolveRoles(roles)
	}
	workerFound, reviewersFound := false, false
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if !ok {
			continue
		}
		lineup = f.resolveLineup(lineup)
		if !workerFound && !lineup.Worker.IsZero() {
			roles.Worker = lineup.Worker
			workerFound = true
		}
		if !reviewersFound && len(lineup.Reviewers) > 0 {
			roles.Reviewers = append([]orchestrate.Role(nil), lineup.Reviewers...)
			reviewersFound = true
		}
		if workerFound && reviewersFound {
			return roles
		}
	}
	return f.resolveRoles(roles)
}

// fillPair supplies a worker and reviewer list from the run's pair wherever they
// are empty. A pair applies to every phase, so an empty slot means the pair
// supplies it rather than the phase having no agents. Reviewers keep the pair's
// list only; a run without a pair keeps its empty list so "no review" still
// means what it says.
func (f *roleForm) fillPair(
	worker orchestrate.Role,
	reviewers []orchestrate.Role,
) (orchestrate.Role, []orchestrate.Role) {
	pair := f.pairRecord()
	if pair == nil {
		return worker, reviewers
	}
	if worker.IsZero() {
		worker = pair.Worker
	}
	if len(reviewers) == 0 {
		reviewers = append([]orchestrate.Role(nil), pair.Reviewers...)
	}
	return worker, reviewers
}

// resolveLineup fills a phase's missing worker from the run's pair and then the
// selected style, and its missing reviewers from the run's pair.
func (f *roleForm) resolveLineup(lineup orchestrate.PhaseLineup) orchestrate.PhaseLineup {
	lineup.Worker, lineup.Reviewers = f.fillPair(lineup.Worker, lineup.Reviewers)
	if lineup.Worker.IsZero() {
		if style, ok := f.selectedStyle(); ok {
			lineup.Worker = style.Roles.Worker
		}
	}
	return lineup
}

// resolveRoles fills a run-wide lineup's missing worker from the run's pair and
// then the selected style, and its missing reviewers from the run's pair.
func (f *roleForm) resolveRoles(roles orchestrate.Roles) orchestrate.Roles {
	roles.Worker, roles.Reviewers = f.fillPair(roles.Worker, roles.Reviewers)
	if roles.Worker.IsZero() {
		if style, ok := f.selectedStyle(); ok {
			roles.Worker = style.Roles.Worker
		}
	}
	return roles
}

// fillPairGaps writes the run's pair into any saved phase lineup that has no
// worker or reviewers. A pair applies to every phase, so a partial roster must
// not make the screen contradict the pair or make the run fail validation.
func (f *roleForm) fillPairGaps() {
	if f.pairRecord() == nil || f.draft == nil || !f.planning {
		return
	}
	changed := false
	for _, phase := range f.phases {
		lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
		if !ok {
			continue
		}
		next := f.resolveLineup(lineup)
		if next.Worker == lineup.Worker && slices.Equal(next.Reviewers, lineup.Reviewers) {
			continue
		}
		f.draft.SyncPhase(next)
		changed = true
	}
	if changed {
		f.syncFromDraft()
	}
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

// cycleCadence moves the selected phase through change, phase, and task. The
// final gate has no cadence, so its form ignores the key. A boundary picker has
// no phase table, so its single lineup owns the key instead.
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
// has no run plan and no styles.
func (f *roleForm) boundary() bool {
	return len(f.startChoices()) == 0
}

// hasRunScope reports whether the run-wide scope adds information. A one-phase
// plan is its own run, so it edits that phase directly.
func (f *roleForm) hasRunScope() bool {
	return f.planning && len(f.phases) > 1
}

// reviewersHidden reports whether the edited phase's reviewers never run where
// the phase does. A change-cadence phase defers its review to the final gate,
// so its reviewer controls and customizer cell hide the saved reviewers. The
// final gate's own form always shows them.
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

// changeTeams raises or lowers the team count. Raising past the widest group
// wraps back to one, so the cycle key never stalls at the limit. Lowering stops
// at one.
func (f *roleForm) changeTeams(delta int) {
	if !f.showTeams() {
		if f.hasTeams() && len(f.startChoices()) > 0 {
			f.errMsg = "teams need an orchestrated run; press → to choose one"
		}
		return
	}
	if f.draft == nil {
		return
	}
	next := f.draft.Teams() + delta
	if delta > 0 && next > f.teamLimit() {
		next = 1
	}
	f.draft.SetTeams(next)
	f.teams = f.draft.Teams()
	f.errMsg = ""
}

const maxRoundsCycleLimit = 10

// displayMaxRounds returns the round budget shown on the Launchpad. On the
// final gate scope it shows the gate's budget; elsewhere it shows the run's.
func (f *roleForm) displayMaxRounds() int {
	if f.scope == scopeFinal && f.draft != nil && f.draft.Final() != nil {
		return f.draft.FinalMaxRounds()
	}
	return f.currentMaxRounds()
}

// changeMaxRounds raises or lowers the round budget on the Launchpad. Raising
// past maxRoundsCycleLimit wraps back to one, while lowering stops at one.
func (f *roleForm) changeMaxRounds(delta int) {
	if f.single() || f.draft == nil {
		return
	}
	cur := max(f.displayMaxRounds(), 1)
	next := cur + delta
	if delta > 0 && next > maxRoundsCycleLimit {
		next = 1
	}
	if next < 1 {
		next = 1
	}
	if f.scope == scopeFinal && f.draft.Final() != nil {
		f.draft.SetFinalMaxRounds(next)
		f.syncFinalRoles()
	} else {
		f.draft.SetMaxRounds(next)
		f.roles.MaxRounds = f.draft.MaxRounds()
		f.syncFinalRoles()
	}
	f.errMsg = ""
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
	f.fillPairGaps()
	f.roles = f.draft.Lineup(f.currentPhase().Number)
	f.normalizeScope()
	f.cursor = 0
	f.errMsg = ""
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
	case "m":
		f.changeMaxRounds(1)
	case "M", "shift+m":
		f.changeMaxRounds(-1)
	case "t", "+", "=", "shift+=", "equal", "plus":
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

// handleKey routes a key to the start screen or the single-lineup picker.
func (f *roleForm) handleKey(key tea.KeyPressMsg) tea.Cmd {
	if f.launchpad() {
		if f.customizer {
			f.handleCustomizerKey(key)
			return nil
		}
		f.handleLaunchpadKey(key)
		return nil
	}
	f.handleBoundaryKey(key)
	return nil
}

// handleBoundaryKey maps the single-lineup picker's keys onto the Launchpad
// grammar: edit the worker or reviewers, cycle the phase cadence, and confirm
// or keep. Selection keys are inert because the picker has one lineup, not rows.
func (f *roleForm) handleBoundaryKey(key tea.KeyPressMsg) {
	switch key.String() {
	case "w":
		f.openEditor(0)
	case "r":
		if !f.single() {
			f.openEditor(1)
		}
	case "a":
		if !f.single() && !f.reviewersHidden() {
			f.addReviewer()
		}
	case "d":
		if !f.single() && !f.reviewersHidden() {
			f.removeLastReviewer()
		}
	case "c":
		if !f.opts.gate {
			f.cycleCadence()
		}
	case "enter", "s", "ctrl+s":
		f.submit()
	case "esc", "q", "ctrl+c":
		f.cancel()
	}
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
	return f.viewBoundary(width)
}

// launchpadLabelWidth is the aligned first column of the Launchpad controls.
const launchpadLabelWidth = 10

// launchpad reports whether the form is showing the start-screen Launchpad.
func (f *roleForm) launchpad() bool {
	return len(f.startChoices()) > 0
}

// viewLaunchpad renders the single-column start screen: a header, the run-wide
// controls, the resume's current task, and the keys that act on them. A fresh
// run omits the raw task excerpt so the screen stays a plan, not a preview.
func (f *roleForm) viewLaunchpad(width int) string {
	content := contentWidth(width, launchpadMaxWidth)
	f.footerLines = 1

	var b strings.Builder
	b.WriteString(f.renderHeader(content))
	b.WriteString("\n\n")
	b.WriteString(f.renderLaunchpadControls(content))
	b.WriteByte('\n')
	if progress := f.renderResumeProgress(content); progress != "" {
		b.WriteByte('\n')
		b.WriteString(progress)
		b.WriteByte('\n')
	}
	if plan := f.renderLaunchpadPlan(content); plan != "" {
		b.WriteByte('\n')
		b.WriteString(plan)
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

// viewBoundary renders the single-lineup picker for a phase boundary or the
// final gate. It uses the Launchpad's row grammar so the same keys edit the
// same slots wherever a person picks agents.
func (f *roleForm) viewBoundary(width int) string {
	content := contentWidth(width, launchpadMaxWidth)
	f.footerLines = 1

	var b strings.Builder
	b.WriteString(f.renderBoundaryHeader(content))
	b.WriteString("\n\n")
	b.WriteString(f.renderBoundaryControls(content))
	if f.errMsg != "" {
		b.WriteString("\n\n")
		b.WriteString(failStyle.Render("  " + f.errMsg))
	}
	if f.discoveryNote != "" {
		b.WriteString("\n\n")
		b.WriteString(subtleStyle.Render("  " + f.discoveryNote))
	}
	b.WriteString("\n\n")
	b.WriteString(f.boundaryHints(content))
	b.WriteByte('\n')
	return b.String()
}

// renderBoundaryHeader names the picker and the lineup it edits.
func (f *roleForm) renderBoundaryHeader(width int) string {
	title := f.paneTitle()
	if f.opts.change != "" {
		title += "  " + f.opts.change
	}
	var meta []string
	if f.opts.phaseLabel != "" {
		meta = append(meta, f.opts.phaseLabel)
	}
	if f.opts.mode != "" {
		meta = append(meta, "mode "+f.opts.mode)
	}
	if rounds := f.currentMaxRounds(); rounds > 0 {
		meta = append(meta, fmt.Sprintf("max %d rounds", rounds))
	}
	lines := []string{renderHeaderBar(title, strings.Join(meta, " · "), width)}
	if f.opts.gate {
		lines = append(lines, subtleStyle.Render(fit(
			"Reviews the whole change after the last phase.",
			width,
		)))
	}
	return strings.Join(lines, "\n")
}

// renderBoundaryControls draws the worker and reviewer rows, plus the note that
// explains where a change-cadence phase's review happens.
func (f *roleForm) renderBoundaryControls(width int) string {
	roles := f.launchpadRoles()
	workerLabel := "Worker"
	if f.single() {
		workerLabel = "Harness"
	}
	workerMeta := "current phase"
	if f.opts.gate {
		workerMeta = "final gate"
	}
	lines := []string{
		renderOptionRow(workerLabel, f.launchpadWorkerValue(roles), workerMeta, "w", width),
	}
	reviewerLabel := "Reviewers"
	reviewerMeta := cadenceDisplay(f.cadence())
	if f.opts.gate {
		reviewerMeta = "final gate"
	}
	lines = append(lines, renderOptionRow(
		reviewerLabel,
		f.boundaryReviewerValue(roles),
		reviewerMeta,
		"r",
		width,
	))
	if f.reviewersHidden() {
		lines = append(lines, subtleStyle.Render(fit("  "+f.hiddenReviewerLine(), width)))
	}
	return strings.Join(lines, "\n")
}

// boundaryReviewerValue names the reviewers that will run for this lineup, or
// says why nothing reviews. A change-cadence phase defers its review to the
// final gate, so the row names that gate instead of reviewers that never run.
func (f *roleForm) boundaryReviewerValue(roles orchestrate.Roles) string {
	if f.reviewersHidden() {
		return subtleStyle.Render("final gate")
	}
	if len(roles.Reviewers) == 0 {
		if f.opts.gate && !f.opts.finalVerify {
			return warnStyle.Render("none · the gate has nothing to run")
		}
		return warnStyle.Render("none · verify still runs")
	}
	return f.rolePills(roles.Reviewers)
}

// boundaryHints is the picker's primary action and plain key footer.
func (f *roleForm) boundaryHints(width int) string {
	label := "Start"
	if f.opts.allowKeep {
		label = "Keep"
	}
	primary := selectedStyle.Render("[ enter  " + label + " ]")
	pairs := []KeyHelp{{Key: "w", Action: "worker"}}
	if !f.single() {
		pairs = append(pairs, KeyHelp{Key: "r", Action: "reviewer"})
		if !f.opts.gate {
			pairs = append(pairs, KeyHelp{Key: "c", Action: "cadence"})
		}
	}
	if f.opts.allowKeep {
		pairs = append(pairs, KeyHelp{Key: "esc", Action: "keep current"})
	} else {
		pairs = append(pairs, KeyHelp{Key: "esc", Action: "cancel"})
	}
	room := width - lipgloss.Width(primary) - 2
	hints := renderFooterHints(pairs, room)
	if hints == "" {
		return fit(primary, width)
	}
	return fit(primary+"  "+hints, width)
}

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
		f.openEditor(0)
	case "r":
		f.openEditor(1)
	case "c":
		if f.scope == scopePhase {
			f.cycleCadence()
		}
	case "x":
		f.resetCustomizerRow()
	case "enter", "s", "ctrl+s":
		f.submit()
	case "esc":
		// Return the Launchpad to the run (or the resume's gate) instead of
		// leaving the last table row as the active assignment.
		f.customizer = false
		f.saveCurrent()
		if f.opts.brief != nil && f.opts.brief.Phase.Number > 0 {
			f.phase = f.phaseIndex(f.opts.brief.Phase.Number)
		}
		f.initScope()
		if f.scope == scopePhase && f.planning {
			f.loadPhase()
		}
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

// openEditor opens the model picker for the selected scope's worker or first
// reviewer. A lineup with no reviewer opens a provisional one that is only
// saved when the person confirms it. The caller sets the scope first.
func (f *roleForm) openEditor(index int) {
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
	if f.hasRunScope() {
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
	content := contentWidth(width, wideContentMaxWidth)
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
// and the final gate row when the gate is on. It computes the run baseline and
// the planned gate once, so every row compares against the same values.
func (f *roleForm) renderCustomizerTable(widths customizerColumnWidths) string {
	phases := f.customizerPhases()
	selected := f.customizerIndex()
	base := f.customizerBaseline()
	finalBase := f.customizerFinalBaseline()
	lines := make([]string, 0, len(phases)+3)
	lines = append(lines, customizerHeader(widths))
	for i, phase := range phases {
		lines = append(lines, f.customizerPhaseRow(phase, i == selected, widths, base))
	}
	if f.final != nil {
		lines = append(lines, subtleStyle.Render(strings.Repeat("─", widths.total())))
		lines = append(lines, f.customizerFinalRow(selected == len(phases), widths, finalBase))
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
	base orchestrate.PhaseLineup,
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
func (f *roleForm) customizerFinalRow(
	selected bool,
	widths customizerColumnWidths,
	base *orchestrate.FinalLineup,
) string {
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
		padCell(f.customizerFinalBuildCell(widths.build, base), widths.build),
		padCell(f.customizerFinalReviewCell(widths.review, base), widths.review),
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
	return overrideCell(identity, width)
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
	return overrideCell(text, width)
}

// customizerFinalBuildCell compares the gate's worker with its planned worker.
func (f *roleForm) customizerFinalBuildCell(width int, base *orchestrate.FinalLineup) string {
	if f.final == nil {
		return ""
	}
	if base != nil && f.final.Worker == base.Worker {
		return subtleStyle.Render(fit("default", width))
	}
	identity := f.roleIdentity(f.final.Worker)
	if identity == "" {
		identity = "none"
	}
	return overrideCell(identity, width)
}

// customizerFinalReviewCell compares the gate's reviewers with its planned
// reviewers. An empty gate warns instead of claiming a review.
func (f *roleForm) customizerFinalReviewCell(width int, base *orchestrate.FinalLineup) string {
	if f.final == nil {
		return ""
	}
	if len(f.final.Reviewers) == 0 {
		return warnStyle.Render(fit("no review", width))
	}
	if base != nil && slices.Equal(f.final.Reviewers, base.Reviewers) {
		return subtleStyle.Render(fit("default", width))
	}
	text := ansi.Strip(f.rolePills(f.final.Reviewers))
	return overrideCell(text, width)
}

// overrideCell renders a per-row override: the value in the accent color with a
// trailing marker, leaving room for the marker inside the cell width.
func overrideCell(text string, width int) string {
	if text == "" {
		text = "none"
	}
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
// The run scope resolves the effective roles across phases, so a pair or a
// mixed roster never displays none or no review when a worker or reviewer
// exists. A resume that stops at the final gate edits that gate instead.
func (f *roleForm) launchpadRoles() orchestrate.Roles {
	switch {
	case f.scope == scopeFinal:
		return f.finalRoles
	case f.hasRunScope():
		return f.effectiveRunRoles()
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
	case f.hasRunScope():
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
	reviewers := roles.Reviewers
	fromFinal := false
	if len(reviewers) == 0 && f.final != nil && len(f.final.Reviewers) > 0 {
		// No inline phase reviews on its own, but a deferred phase still
		// reaches the final gate, so name the agents that will run there.
		reviewers = f.final.Reviewers
		fromFinal = true
	}
	if len(reviewers) == 0 {
		return warnStyle.Render("no review")
	}
	value := f.rolePills(reviewers)
	if overrides := f.reviewerOverrides(reviewers); !fromFinal && overrides > 0 {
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
		if f.final != nil && len(f.final.Reviewers) > 0 {
			return "final gate only"
		}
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
		roundsNote := ""
		if f.scope == scopeFinal {
			roundsNote = "final gate"
		}
		lines = append(lines, renderOptionRow(
			"Rounds",
			valueStyle.Render(strconv.Itoa(f.displayMaxRounds())),
			roundsNote,
			"m",
			width,
		))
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

// launchpadPlanRow is one phase or final-gate row on the start screen.
type launchpadPlanRow struct {
	marker string
	number string
	title  string
	meta   string
	worker string
	review string
}

// launchpadPlanWidths are the aligned schedule columns.
type launchpadPlanWidths struct {
	number   int
	title    int
	meta     int
	worker   int
	review   int
	showMeta bool
}

// renderLaunchpadPlan draws the inline phase and final-gate schedule. Every row
// names the worker and when its review runs, so a person sees the whole run
// without opening the Phase Customizer. A long plan folds behind a quiet count.
func (f *roleForm) renderLaunchpadPlan(width int) string {
	rows := f.launchpadPlanRows()
	if len(rows) == 0 {
		return ""
	}
	widths := launchpadPlanWidthsFor(width, rows)
	lines := make([]string, len(rows))
	for i, row := range rows {
		lines[i] = renderLaunchpadPlanRow(row, widths, width)
	}
	if budget := f.launchpadPlanBudget(); budget > 0 && len(lines) > budget {
		if done := f.completedPhaseCount(); done > 0 {
			lines = foldResumeLaunchpadPlan(lines, budget, done, f.final != nil)
		} else {
			lines = foldLaunchpadPlan(lines, budget, f.final != nil)
		}
	}
	return strings.Join(lines, "\n")
}

// completedPhaseCount is how many leading phases a resumed run already
// finished. Folding those first keeps the phase the resume continues on screen.
func (f *roleForm) completedPhaseCount() int {
	resume := f.opts.resume
	if resume == nil {
		return 0
	}
	if view := f.resumeView(); view != nil {
		done := 0
		for _, phase := range f.phases {
			saved := viewPhaseByNumber(view, phase.Number)
			if saved == nil || saved.State != runview.PhaseDone {
				break
			}
			done++
		}
		return done
	}
	if resume.Stage != "" {
		return len(f.phases)
	}
	done := 0
	for _, phase := range f.phases {
		if phase.Number >= resume.Phase {
			break
		}
		done++
	}
	return done
}

// launchpadPlanRows builds one row per phase and the final gate. The rows read
// the same resolved lineups the controls do, so a pair fills empty phases and a
// mixed cadence shows each phase's own review timing.
func (f *roleForm) launchpadPlanRows() []launchpadPlanRow {
	if !f.planning || f.opts.brief == nil || len(f.phases) == 0 {
		return nil
	}
	rows := make([]launchpadPlanRow, 0, len(f.phases)+1)
	for _, phase := range f.phases {
		lineup := f.launchpadPhaseLineup(phase)
		rows = append(rows, launchpadPlanRow{
			marker: f.launchpadPlanMarker(phase),
			number: fmt.Sprintf("P%d", phase.Number),
			title:  valueStyle.Render(launchpadPhaseTitle(phase)),
			meta:   f.launchpadPhaseMeta(phase),
			worker: f.launchpadModelName(lineup.Worker),
			review: f.launchpadReviewTiming(lineup, f.effectiveCadence(lineup.Cadence)),
		})
	}
	if f.final != nil {
		rows = append(rows, f.launchpadFinalRow())
	}
	return rows
}

// launchpadPhaseLineup is a phase's saved lineup with the run's pair and style
// filling any gap, the same resolution the Launchpad controls use.
func (f *roleForm) launchpadPhaseLineup(phase change.Phase) orchestrate.PhaseLineup {
	lineup, ok := orchestrate.FindLineup(f.roster, phase.Number)
	if !ok {
		lineup = f.roles.ForPhase(phase.Number, phase.Name)
	}
	return f.resolveLineup(lineup)
}

// launchpadPlanMarker marks a phase's resume state. A fresh run has no marker,
// so the schedule reads as a plan rather than a progress table. A loaded run
// view is the truth; the saved position only fills in when it is unavailable.
func (f *roleForm) launchpadPlanMarker(phase change.Phase) string {
	if view := f.resumeView(); view != nil {
		if saved := viewPhaseByNumber(view, phase.Number); saved != nil {
			return launchpadStateMarker(saved.State)
		}
	}
	resume := f.opts.resume
	if resume == nil {
		return "  "
	}
	if resume.Stage != "" || phase.Number < resume.Phase {
		return okStyle.Render("✓ ")
	}
	if phase.Number == resume.Phase {
		return selectedStyle.Render("▸ ")
	}
	return subtleStyle.Render("○ ")
}

// launchpadStateMarker words a saved phase state as a resume marker.
func launchpadStateMarker(state runview.PhaseState) string {
	switch state {
	case runview.PhaseDone:
		return okStyle.Render("✓ ")
	case runview.PhaseActive:
		return selectedStyle.Render("▸ ")
	default:
		return subtleStyle.Render("○ ")
	}
}

// launchpadFinalMarker marks the final gate on a resume. It is active while a
// run is stopped in the gate and done once the run moves past it.
func (f *roleForm) launchpadFinalMarker() string {
	if view := f.resumeView(); view != nil && view.Final != nil {
		switch view.Final.State {
		case runview.TaskDone:
			return okStyle.Render("✓ ")
		case runview.TaskWorking, runview.TaskReview:
			return selectedStyle.Render("▸ ")
		default:
			return subtleStyle.Render("○ ")
		}
	}
	resume := f.opts.resume
	switch {
	case resume == nil:
		return "  "
	case resume.Stage == StageFinalGate:
		return selectedStyle.Render("▸ ")
	case resume.Stage != "":
		return okStyle.Render("✓ ")
	default:
		return subtleStyle.Render("○ ")
	}
}

// launchpadFinalRow is the schedule's final-gate row. It names the worker that
// fixes findings, the reviewers, and whether the docs pass runs, so phase
// review and gate review read differently at a glance.
func (f *roleForm) launchpadFinalRow() launchpadPlanRow {
	if f.final == nil {
		return launchpadPlanRow{}
	}
	worker := f.launchpadModelName(f.final.Worker)
	if worker == "" {
		worker = subtleStyle.Render("inherits last phase")
	}
	return launchpadPlanRow{
		marker: f.launchpadFinalMarker(),
		number: "FG",
		title:  valueStyle.Render("Final gate"),
		meta:   subtleStyle.Render("whole change"),
		worker: worker,
		review: f.launchpadFinalReview(),
	}
}

// launchpadModelName is a role's friendly model name. The schedule has one
// model column, so a harness default and an unresolved tier stay explicit
// instead of rendering an empty cell. An effort follows the model, and a
// harness default with an effort names the level instead of "default".
func (f *roleForm) launchpadModelName(role orchestrate.Role) string {
	if role.IsZero() {
		return ""
	}
	effort := shownEffort(role)
	model := role.Model
	if model == "" {
		if role.Tier == "" {
			if effort != "" {
				return styledHarness(role.Harness) + " · " + subtleStyle.Render(effort)
			}
			return styledHarness(role.Harness) + subtleStyle.Render(" · default")
		}
		model = f.opts.catalog.ModelFor(role)
		if model == "" {
			return effortSuffix(
				styledHarness(role.Harness)+subtleStyle.Render(" · model unavailable"),
				effort,
			)
		}
	}
	name := f.opts.catalog.NameFor(role.Harness, model)
	if strings.TrimSpace(name) == "" {
		name = parseModelID(model).Name
	}
	return effortSuffix(styledModelName(model, name), effort)
}

// launchpadReviewerNames names a reviewer list by model.
func (f *roleForm) launchpadReviewerNames(roles []orchestrate.Role) string {
	parts := make([]string, 0, len(roles))
	for _, role := range roles {
		if name := f.launchpadModelName(role); name != "" {
			parts = append(parts, name)
		}
	}
	if len(parts) == 0 {
		return warnStyle.Render("no review")
	}
	return strings.Join(parts, subtleStyle.Render(" + "))
}

// launchpadPhaseMeta is the phase's ratings and task progress. A resumed run
// replaces that with what a phase already spent and finished, but a queued
// phase has no result yet, so it keeps its ratings and brief task count. A
// narrow screen drops this column before it shortens a model name.
func (f *roleForm) launchpadPhaseMeta(phase change.Phase) string {
	if view := f.resumeView(); view != nil {
		if saved := viewPhaseByNumber(view, phase.Number); saved != nil && saved.State != runview.PhaseQueued {
			if result := resumePhaseMeta(saved); result != "" {
				return result
			}
		}
	}
	var parts []string
	if badges := ratingBadges(phase.Ratings()); badges != "" {
		parts = append(parts, badges)
	}
	done, total := phaseCounts(phase)
	if total > 0 {
		parts = append(parts, subtleStyle.Render(fmt.Sprintf("%d/%d", done, total)))
	}
	return strings.Join(parts, subtleStyle.Render(" · "))
}

// resumePhaseMeta words a resumed phase's finished tasks, active time, and
// spend. Callers only pass a started phase; a queued phase keeps its ratings.
func resumePhaseMeta(phase *runview.Phase) string {
	var parts []string
	if phase.TasksTotal > 0 {
		parts = append(parts, fmt.Sprintf("%d/%d", phase.TasksDone, phase.TasksTotal))
	}
	if phase.Usage.DurationMS > 0 {
		parts = append(parts, resumeDuration(time.Duration(phase.Usage.DurationMS)*time.Millisecond))
	}
	if phase.Usage.HasCost {
		parts = append(parts, formatPlanCost(phase.Usage.CostUSD))
	}
	return strings.Join(parts, subtleStyle.Render(" · "))
}

// resumeDuration drops a zero-seconds tail so a whole-minute phase reads "18m"
// rather than "18m0s".
func resumeDuration(d time.Duration) string {
	d = max(d, 0).Round(time.Second)
	if d >= time.Minute && d < time.Hour && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return formatPlanDuration(d)
}

// resumeView is the loaded run a resume continues, or nil for a fresh run or a
// run that could not be read.
func (f *roleForm) resumeView() *runview.View {
	if f.opts.resume == nil {
		return nil
	}
	return f.opts.resume.View
}

// viewPhaseByNumber finds a saved phase in a loaded run.
func viewPhaseByNumber(view *runview.View, number int) *runview.Phase {
	for i := range view.Phases {
		if view.Phases[i].Number == number {
			return &view.Phases[i]
		}
	}
	return nil
}

// launchpadReviewTiming says where a phase's review happens and with which
// models. A change-cadence phase defers to the gate; a phase with no reviewers
// warns instead of implying a review that will not run.
func (f *roleForm) launchpadReviewTiming(lineup orchestrate.PhaseLineup, cadence string) string {
	switch cadence {
	case config.CadencePhase, config.CadenceTask:
		if len(lineup.Reviewers) == 0 {
			return warnStyle.Render("no review")
		}
		label := "per phase"
		if cadence == config.CadenceTask {
			label = "per task"
		}
		return subtleStyle.Render(label+" · ") + f.launchpadReviewerNames(lineup.Reviewers)
	default:
		if f.final != nil && len(f.final.Reviewers) > 0 {
			return subtleStyle.Render("final gate")
		}
		if f.final != nil && f.finalDocsPass() {
			return subtleStyle.Render("final gate · docs")
		}
		return warnStyle.Render("no review")
	}
}

// launchpadFinalReview names the gate's reviewers and the docs pass.
func (f *roleForm) launchpadFinalReview() string {
	if f.final == nil {
		return ""
	}
	parts := make([]string, 0, 2)
	if len(f.final.Reviewers) > 0 {
		parts = append(parts, f.launchpadReviewerNames(f.final.Reviewers))
	}
	if f.finalDocsPass() {
		parts = append(parts, subtleStyle.Render("docs"))
	}
	if len(parts) == 0 {
		return warnStyle.Render("no review")
	}
	return strings.Join(parts, subtleStyle.Render(" + "))
}

// finalDocsPass reports whether the final docs review runs. A resume carries
// the config the resumed run will execute with through ResumeInfo, while a
// fresh run reads the chosen start choice.
func (f *roleForm) finalDocsPass() bool {
	if f.opts.resume != nil {
		return f.opts.resume.DocsPass
	}
	choice, ok := f.selectedStyle()
	if !ok || choice.FinalConfig == nil {
		return false
	}
	return choice.FinalConfig.DocsPass
}

// launchpadPlanWidthsFor splits the schedule across aligned columns. It starts
// from each column's natural width and gives up a title before a model name and
// drops ratings before either. A very narrow screen still shortens the review
// cell so no row overflows.
func launchpadPlanWidthsFor(width int, rows []launchpadPlanRow) launchpadPlanWidths {
	const (
		markerWidth = 2
		numberWidth = 3
		columnGap   = 2
		minTitle    = 10
		minWorker   = 12
		minReview   = 12
	)
	showMeta := width >= narrowLaunchpadWidth
	metaIdeal := 0
	if showMeta {
		for _, row := range rows {
			metaIdeal = max(metaIdeal, lipgloss.Width(row.meta))
		}
		metaIdeal = min(metaIdeal, 24)
		showMeta = metaIdeal > 0
	}
	titleIdeal, workerIdeal, reviewIdeal := 0, 0, 0
	for _, row := range rows {
		titleIdeal = max(titleIdeal, lipgloss.Width(row.title))
		workerIdeal = max(workerIdeal, lipgloss.Width(row.worker))
		reviewIdeal = max(reviewIdeal, lipgloss.Width(row.review))
	}
	titleIdeal = min(titleIdeal, 34)

	for {
		columns := 4
		meta := 0
		if showMeta {
			columns = 5
			meta = metaIdeal
		}
		remaining := width - markerWidth - numberWidth - columnGap*(columns-1) - meta
		title := min(titleIdeal, max(remaining, minTitle))
		worker, review := workerIdeal, reviewIdeal
		excess := title + worker + review - remaining
		if excess > 0 {
			cut := min(excess, max(title-minTitle, 0))
			title -= cut
			excess -= cut
		}
		if excess > 0 && showMeta {
			showMeta = false
			continue
		}
		if excess > 0 {
			cut := min(excess, max(worker-minWorker, 0))
			worker -= cut
			excess -= cut
		}
		if excess > 0 {
			cut := min(excess, max(review-minReview, 0))
			review -= cut
		}
		return launchpadPlanWidths{
			number:   numberWidth,
			title:    title,
			meta:     meta,
			worker:   worker,
			review:   review,
			showMeta: showMeta,
		}
	}
}

// renderLaunchpadPlanRow draws one aligned schedule row.
func renderLaunchpadPlanRow(row launchpadPlanRow, widths launchpadPlanWidths, width int) string {
	cells := []string{
		row.marker + padCell(row.number, widths.number),
		padCell(fit(row.title, widths.title), widths.title),
	}
	if widths.showMeta {
		cells = append(cells, padCell(fit(row.meta, widths.meta), widths.meta))
	}
	cells = append(cells,
		padCell(fit(row.worker, widths.worker), widths.worker),
		fit(row.review, widths.review),
	)
	return fit(strings.TrimRight(strings.Join(cells, "  "), " "), width)
}

// Launchpad height reserves, counted in rendered lines. Each constant covers
// the part of viewLaunchpad that is not the schedule, so a new header, footer,
// or progress line has an obvious place to update.
const (
	// launchpadChromeLines is the header, controls, footer, and their blank
	// separators before the schedule.
	launchpadChromeLines = 13
	// pairHeaderLines is the header's pair name, source, and reason.
	pairHeaderLines = 1
	// checksSourceLines is the header's `checks from` line.
	checksSourceLines = 1
	// resumeProgressLines is the `Resume at` line, the `Progress` line, and
	// their blank separators.
	resumeProgressLines = 3
	// mixedRosterLines is the controls' `mixed across phases` note.
	mixedRosterLines = 1
	// errorLines is the inline error message.
	errorLines = 1
	// discoveryLines is the header's gate discovery remedy.
	discoveryLines = 1
)

// launchpadPlanBudget is how many schedule rows fit before the footer. A zero
// height means the screen has not seen a window size, so it shows every row.
func (f *roleForm) launchpadPlanBudget() int {
	if f.height <= 0 {
		return 0
	}
	reserve := launchpadChromeLines
	if f.pairRecord() != nil {
		reserve += pairHeaderLines
	}
	if style, ok := f.selectedStyle(); ok && style.ChecksFrom != "" {
		reserve += checksSourceLines
	}
	if f.opts.resume != nil {
		reserve += resumeProgressLines
	}
	if f.runWorkerMixed || f.runReviewersMixed {
		reserve += mixedRosterLines
	}
	if f.errMsg != "" {
		reserve += errorLines
	}
	if f.discoveryNote != "" {
		reserve += discoveryLines
	}
	return max(f.height-reserve, 4)
}

// foldLaunchpadPlan caps a long schedule and keeps the final gate row visible.
// The count points at `p`, which opens the full table.
func foldLaunchpadPlan(lines []string, budget int, hasFinal bool) []string {
	if budget <= 0 || len(lines) <= budget {
		return lines
	}
	if hasFinal && len(lines) > 1 {
		head := lines[:len(lines)-1]
		visible := min(len(head), max(budget-2, 1))
		out := append([]string(nil), head[:visible]...)
		out = append(out, launchpadPlanMore(len(lines)-visible-1))
		return append(out, lines[len(lines)-1])
	}
	visible := max(budget-1, 1)
	out := append([]string(nil), lines[:visible]...)
	return append(out, launchpadPlanMore(len(lines)-visible))
}

// foldResumeLaunchpadPlan makes room by folding finished phases first, so the
// phase a resume continues and the final gate stay visible on a long plan.
func foldResumeLaunchpadPlan(lines []string, budget, done int, hasFinal bool) []string {
	if budget <= 0 || len(lines) <= budget {
		return lines
	}
	finalLine := ""
	head := lines
	if hasFinal && len(lines) > 1 {
		finalLine = lines[len(lines)-1]
		head = lines[:len(lines)-1]
	}
	done = min(done, len(head))
	if done <= 0 {
		return foldLaunchpadPlan(lines, budget, hasFinal)
	}
	tail := head[done:]
	out := []string{subtleStyle.Render(fmt.Sprintf("  ↑ %d earlier phases", done))}
	reserve := len(out)
	if finalLine != "" {
		reserve++
	}
	visible := len(tail)
	if reserve+visible > budget {
		visible = max(budget-reserve-1, 0)
	}
	visible = min(visible, len(tail))
	out = append(out, tail[:visible]...)
	if hidden := len(tail) - visible; hidden > 0 {
		out = append(out, launchpadPlanMore(hidden))
	}
	if finalLine != "" {
		out = append(out, finalLine)
	}
	if len(out) > budget {
		return foldLaunchpadPlan(lines, budget, hasFinal)
	}
	return out
}

// launchpadPlanMore is the folded-plan summary line.
func launchpadPlanMore(hidden int) string {
	return subtleStyle.Render(fmt.Sprintf("  +%d more (press p for all)", hidden))
}

// launchpadPhaseTitle drops a leading "Phase N:" from a heading so the
// schedule's title column starts with the work, not a repeated number.
func launchpadPhaseTitle(phase change.Phase) string {
	name := strings.TrimSpace(phase.Name)
	lower := strings.ToLower(name)
	for _, prefix := range []string{
		fmt.Sprintf("phase %d:", phase.Number),
		fmt.Sprintf("phase %d ", phase.Number),
	} {
		if strings.HasPrefix(lower, prefix) {
			name = strings.TrimSpace(name[len(prefix):])
			break
		}
	}
	if name == "" {
		return fmt.Sprintf("Phase %d", phase.Number)
	}
	return name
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

// renderResumeProgress says where a resumed run stopped and what it has spent.
// A fresh run has no resume, so it draws nothing.
func (f *roleForm) renderResumeProgress(width int) string {
	resume := f.opts.resume
	if resume == nil {
		return ""
	}
	at := labelStyle.Render(padRight("Resume at", launchpadLabelWidth)) + "  " +
		valueStyle.Render(f.resumeAtLabel())
	if resume.StopReason != "" {
		at += subtleStyle.Render(" · stopped: " + resume.StopReason)
	}
	lines := []string{fit(at, width)}
	if totals := f.resumeTotals(); totals != "" {
		line := labelStyle.Render(padRight("Progress", launchpadLabelWidth)) + "  " +
			subtleStyle.Render(totals)
		lines = append(lines, fit(line, width))
	}
	return strings.Join(lines, "\n")
}

// resumeAtLabel names the phase, task, and round a resume continues, or the
// final gate's stage. It reads the saved run view for names when present.
func (f *roleForm) resumeAtLabel() string {
	resume := f.opts.resume
	if resume == nil {
		return ""
	}
	if resume.Stage != "" {
		label := resume.Stage
		if resume.Stage == StageFinalGate {
			if view := f.resumeView(); view != nil && view.Final != nil && view.Final.Stage != "" {
				label += " · " + view.Final.Stage
			}
		}
		return fmt.Sprintf("%s · round %d", label, resume.Round)
	}
	return fmt.Sprintf(
		"%s · task %d · round %d",
		PhaseLabel(resume.Phase, f.resumePhaseName(resume.Phase)),
		resume.Task,
		resume.Round,
	)
}

// resumePhaseName finds a phase's design name for the resume line.
func (f *roleForm) resumePhaseName(number int) string {
	if f.opts.brief == nil {
		return ""
	}
	for _, phase := range f.opts.brief.Phases {
		if phase.Number == number {
			return phase.Name
		}
	}
	if f.opts.brief.Phase.Number == number {
		return f.opts.brief.Phase.Name
	}
	return ""
}

// resumeTotals words the run's active time, spend, and task progress. It falls
// back to the brief's counts when the run view is unavailable.
func (f *roleForm) resumeTotals() string {
	resume := f.opts.resume
	if resume == nil {
		return ""
	}
	var parts []string
	if view := f.resumeView(); view != nil {
		if view.Usage.HasCost {
			parts = append(parts, "Spent "+formatPlanCost(view.Usage.CostUSD))
		}
		if view.Usage.DurationMS > 0 {
			elapsed := time.Duration(view.Usage.DurationMS) * time.Millisecond
			parts = append(parts, resumeDuration(elapsed)+" active")
		}
		if view.TasksTotal > 0 {
			parts = append(parts, fmt.Sprintf("%d/%d tasks", view.TasksDone, view.TasksTotal))
		}
	}
	if len(parts) == 0 && f.opts.brief != nil {
		parts = append(parts, fmt.Sprintf("%d/%d tasks", f.opts.brief.Done, f.opts.brief.Total))
	}
	return strings.Join(parts, " · ")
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

// openLaunchpadEditor points the launchpad's worker or reviewer key at the
// run-wide lineup before opening the model picker. A resume that stops at the
// gate keeps editing that gate.
func (f *roleForm) openLaunchpadEditor(index int) {
	if f.scope != scopeFinal {
		switch {
		case f.hasRunScope():
			f.scope = scopeRun
			f.loadRun()
		case f.planning:
			f.scope = scopePhase
			f.loadPhase()
		}
	}
	f.openEditor(index)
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
		pairs = append(pairs, KeyHelp{Key: "m", Action: "rounds"})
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
		if badges := ratingBadges(f.opts.brief.Ratings); badges != "" && width >= narrowLaunchpadWidth {
			meta = append(meta, badges)
		}
	}
	if !f.single() {
		if rounds := f.displayMaxRounds(); rounds > 0 {
			meta = append(meta, fmt.Sprintf("max %d rounds", rounds))
		}
	}
	lines := []string{renderHeaderBar(title, strings.Join(meta, " · "), width)}

	// The Launchpad body owns the concise resume line, so the header only
	// repeats the saved position inside the Phase Customizer.
	if f.opts.resume != nil && f.customizer {
		resume := f.opts.resume
		lines = append(lines, fit(
			labelStyle.Render("Resume: ")+subtleStyle.Render(resumeSummary(resume)),
			width,
		))
		if resume.StopReason != "" {
			lines = append(lines, fit(
				labelStyle.Render("Stopped: ")+subtleStyle.Render(resume.StopReason),
				width,
			))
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
			lines = append(lines, wrapInlineStyled("⚠ "+warning.Text, max(width-2, 20), warnStyle)...)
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

// trimRatingReason strips the parentheses a ratings line keeps around its
// reason, and any surrounding whitespace.
func trimRatingReason(reason string) string {
	reason = strings.TrimSpace(reason)
	reason = strings.TrimPrefix(reason, "(")
	reason = strings.TrimSuffix(reason, ")")
	return strings.TrimSpace(reason)
}

// cadenceSuggestionNote words a suggested cadence's source and reason, so a
// person can see why the screen picked it.
func cadenceSuggestionNote(lineup orchestrate.PhaseLineup) string {
	if lineup.CadenceSource != "suggested" || lineup.CadenceReason == "" {
		return ""
	}
	return "suggested · " + lineup.CadenceReason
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
// from, and the reason a suggestion ranked it. The worker and reviewer models
// live on the Worker and Reviewers rows, so repeating them here only competes
// for the width those rows need. A narrow screen keeps the source badge and
// drops the reason.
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
	if reason := strings.TrimSpace(pair.Reason); reason != "" && width >= narrowLaunchpadWidth {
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
	// effort is the reasoning level attached to the role. It stays empty for
	// a harness that encodes effort in its model slug, such as agy.
	effort   string
	custom   bool
	input    textinput.Model
	width    int
	height   int
	done     bool
	canceled bool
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
	editor.effort = editor.supportedEffort(role.Effort)
	input := textinput.New()
	input.Placeholder = "exact model id"
	input.CharLimit = 120
	input.Prompt = "  "
	editor.input = input
	editor.rebuildModels()
	editor.setSize(width, 0)
	return editor
}

// supportsEffort reports whether the selected harness accepts a separate effort
// level. Only harnesses that forward the setting offer the cycle key.
func (e *roleEditor) supportsEffort() bool {
	return harness.SupportsEffort(e.harnesses[e.harness].Name)
}

// supportedEffort keeps an effort only when the selected harness forwards it.
// A harness such as agy encodes effort in its model slug, so a separate level
// would conflict with the model it names.
func (e *roleEditor) supportedEffort(effort string) string {
	if e.supportsEffort() {
		return effort
	}
	return ""
}

// cycleEffort moves through the effort levels and wraps back to the harness
// default. An unknown saved level resets to default.
func (e *roleEditor) cycleEffort() {
	index := slices.Index(config.EffortLevels, e.effort)
	switch {
	case e.effort == "":
		e.effort = config.EffortLevels[0]
	case index < 0 || index == len(config.EffortLevels)-1:
		e.effort = ""
	default:
		e.effort = config.EffortLevels[index+1]
	}
}

// effortLabel is the picker's display for the active effort.
func (e *roleEditor) effortLabel() string {
	if e.effort == "" {
		return "default"
	}
	return e.effort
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
	e.effort = e.supportedEffort(e.effort)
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
			e.role = orchestrate.Role{
				Harness: e.harnesses[e.harness].Name,
				Model:   model,
				Effort:  e.effort,
			}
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
		e.role.Effort = e.effort
		e.done = true
	case "c":
		e.custom = true
		e.input.Focus()
		return textinput.Blink
	case "e":
		if e.supportsEffort() {
			e.cycleEffort()
		}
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
	e.effort = e.supportedEffort(e.effort)
	e.role = orchestrate.Role{Harness: e.harnesses[e.harness].Name, Effort: e.effort}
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
	b.WriteByte('\n')
	if e.supportsEffort() {
		b.WriteString(subtleStyle.Render("Effort  ") + valueStyle.Render(e.effortLabel()))
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	if e.warning != "" {
		for _, line := range wrapInlineStyled(e.warning, width, warnStyle) {
			b.WriteString(line)
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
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

	if mw := e.modelWarning(); mw != "" {
		b.WriteByte('\n')
		for _, line := range wrapInlineStyled("⚠ "+mw, max(width-2, 20), warnStyle) {
			b.WriteString("  " + line)
			b.WriteByte('\n')
		}
	}

	if e.catalog.HasQuality() {
		if choice, ok := e.selectedChoice(); !ok || choice.Quality == nil {
			b.WriteByte('\n')
			b.WriteString(subtleStyle.Render("  " + fit(quality.Attribution, width-4)))
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	hints := []KeyHelp{
		{Key: "↑/↓", Action: "move"},
		{Key: "pgup/pgdn", Action: "page"},
		{Key: "tab", Action: "switch column"},
		{Key: "enter", Action: "choose"},
		{Key: "c", Action: "custom model"},
	}
	if e.supportsEffort() {
		hints = append(hints, KeyHelp{Key: "e", Action: "effort"})
	}
	hints = append(hints, KeyHelp{Key: "esc", Action: "back"})
	b.WriteString(renderFooterHints(hints, width))
	b.WriteByte('\n')
	return b.String()
}

// modelWarning returns a non-blocking note for the currently highlighted
// harness and model, such as OpenCode ignoring --model in interactive sessions.
func (e *roleEditor) modelWarning() string {
	if e.harness < 0 || e.harness >= len(e.harnesses) {
		return ""
	}
	h := e.harnesses[e.harness]
	if h.Name != "opencode" {
		return ""
	}
	var warnings []string
	if modelID := e.exactID(); modelID != "" &&
		(h.DefaultModel == "" || modelID != h.DefaultModel) {
		warnings = append(warnings, harness.OpencodeInteractiveModelWarning(modelID, h.DefaultModel))
	}
	if e.effort != "" {
		warnings = append(warnings, harness.OpencodeInteractiveEffortWarning(e.effort))
	}
	return strings.Join(warnings, " ")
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
