package orchestrate

import (
	"fmt"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
)

// DraftResult is the validated run setup a Draft produces on submit.
type DraftResult struct {
	Style   string
	Profile string
	Roles   Roles
	Roster  []PhaseLineup
	Final   *FinalLineup
	Pair    *PairRecord
	Teams   int
	Plan    *ResumePlan
}

// Draft is a run setup being edited. A start screen makes one from a
// StartChoice and the phases ahead; a resume preview makes one from a
// ResumePlan and the phases ahead.
type Draft struct {
	choice               StartChoice
	plan                 *ResumePlan
	fromResume           bool
	maxRounds            int
	phases               []change.Phase
	planning             bool
	roles                Roles
	roster               []PhaseLineup
	pair                 *PairRecord
	pairRating           string
	final                *FinalLineup
	finalWorkerEdited    bool
	finalMaxRoundsEdited bool
	finalWorkerFromRun   bool
	finalErr             error
	teams                int
}

// NewDraft builds an editable draft from a start choice and the phases ahead.
func NewDraft(choice StartChoice, phases []change.Phase) Draft {
	c := choice
	c.Roles.Reviewers = append([]Role(nil), choice.Roles.Reviewers...)
	c.Roster = CloneLineups(choice.Roster)
	if choice.Final != nil {
		f := choice.Final.Clone()
		c.Final = &f
	}

	d := Draft{
		choice:     c,
		maxRounds:  c.Roles.MaxRounds,
		phases:     append([]change.Phase(nil), phases...),
		roles:      c.Roles,
		pairRating: c.PairRating,
	}
	if c.Pair != nil {
		pair := c.Pair.Clone()
		d.pair = &pair
	}
	d.roles.Reviewers = append([]Role(nil), c.Roles.Reviewers...)
	d.SetTeams(c.Teams)

	if len(d.phases) > 0 && d.choice.Style != StyleSingle &&
		(len(d.choice.Roster) > 0 || len(d.phases) > 1 || d.choice.brief != nil) {
		d.planning = true
		d.initRoster(c.Roster)
	}
	d.recomputeFinalAfterEdit(false)
	return d
}

// ResumeDraft builds an editable draft from a resume plan and the phases ahead.
func ResumeDraft(plan ResumePlan, phases []change.Phase) Draft {
	p := plan
	p.Roles.Reviewers = append([]Role(nil), plan.Roles.Reviewers...)
	p.Roster = CloneLineups(plan.Roster)
	if plan.Final != nil {
		f := plan.Final.Clone()
		p.Final = &f
	}

	d := Draft{
		plan:       &p,
		fromResume: true,
		maxRounds:  p.Roles.MaxRounds,
		phases:     append([]change.Phase(nil), phases...),
		roles:      p.Roles,
	}
	d.roles.Reviewers = append([]Role(nil), p.Roles.Reviewers...)
	d.SetTeams(p.Teams)

	if len(p.Roster) > 0 && len(d.phases) > 0 {
		d.planning = true
		d.initRoster(p.Roster)
	}
	if p.Final != nil {
		final := p.Final.Clone()
		d.final = &final
		d.finalWorkerFromRun = d.finalWorkerMatchesLast(final.Worker)
	}
	return d
}

// Planning reports whether the draft tracks a lineup per phase.
func (d *Draft) Planning() bool {
	return d.planning
}

// Teams returns the current team count.
func (d *Draft) Teams() int {
	return d.teams
}

// TeamLimit returns the widest parallel group in the phases ahead, or zero when
// no phase belongs to a group.
func (d *Draft) TeamLimit() int {
	counts := make(map[string]int)
	widest := 0
	for _, phase := range d.phases {
		if phase.Group == "" {
			continue
		}
		counts[phase.Group]++
		widest = max(widest, counts[phase.Group])
	}
	return widest
}

// Err returns the last final-gate planning error, or nil.
func (d *Draft) Err() error {
	return d.finalErr
}

// SetPhase writes a person's edit to one phase, clearing any prefilled profile
// marker and replanning the final gate.
func (d *Draft) SetPhase(lineup PhaseLineup) {
	d.setPhase(lineup, true)
}

// SyncPhase updates one phase's worker, reviewers, and cadence after catalog
// normalization while preserving any prefilled profile marker.
func (d *Draft) SyncPhase(lineup PhaseLineup) {
	d.setPhase(lineup, false)
}

func (d *Draft) setPhase(lineup PhaseLineup, clearProfile bool) {
	existing, hadExisting := FindLineup(d.roster, lineup.Phase)
	if clearProfile {
		lineup.Profile = ""
	} else if d.planning && hadExisting {
		lineup.Profile = existing.Profile
		lineup.CadenceSource = existing.CadenceSource
		lineup.CadenceReason = existing.CadenceReason
	}
	if clearProfile && hadExisting && existing.Cadence == lineup.Cadence {
		// A person who changed only the agents keeps the cadence source.
		lineup.CadenceSource = existing.CadenceSource
		lineup.CadenceReason = existing.CadenceReason
	} else if clearProfile && (!hadExisting || existing.Cadence != lineup.Cadence) {
		lineup.CadenceSource = "edit"
		lineup.CadenceReason = ""
	}
	lineup.Reviewers = append([]Role(nil), lineup.Reviewers...)
	if d.planning {
		d.roster = SetLineup(d.roster, lineup)
	} else {
		d.roles.Worker = lineup.Worker
		d.roles.Reviewers = lineup.Reviewers
		d.roles.Cadence = lineup.Cadence
	}
	d.recomputeFinalAfterEdit(false)
}

// SetAll applies a run-wide worker and reviewer edit to every phase, preserving
// each phase's cadence, clearing prefilled profile markers, and replanning the
// final gate.
func (d *Draft) SetAll(roles Roles) {
	if d.planning {
		for _, phase := range d.phases {
			lineup := roles.ForPhase(phase.Number, phase.Name)
			if existing, ok := FindLineup(d.roster, phase.Number); ok {
				lineup.Cadence = existing.Cadence
				lineup.CadenceSource = existing.CadenceSource
				lineup.CadenceReason = existing.CadenceReason
			}
			lineup.Profile = ""
			d.roster = SetLineup(d.roster, lineup)
		}
	} else {
		d.roles.Worker = roles.Worker
		d.roles.Reviewers = append([]Role(nil), roles.Reviewers...)
	}
	if !d.fromResume {
		d.pair = d.editedPair(roles)
	}
	d.recomputeFinalAfterEdit(true)
}

// editedPair records a person's run-wide lineup as the run's pair. The name is
// dropped because the edited lineup no longer matches a configured pair. The
// rating comes from the start choice, so an edit from a plain orchestrated
// choice still reaches history for the same rating.
func (d *Draft) editedPair(roles Roles) *PairRecord {
	record := PairRecord{
		Worker:    roles.Worker,
		Reviewers: append([]Role(nil), roles.Reviewers...),
		Rating:    d.pairRating,
		Source:    PairSourceEdited,
	}
	if record.Rating == "" && d.pair != nil {
		record.Rating = d.pair.Rating
	}
	return &record
}

// SetFinal updates the final gate's worker and reviewers. When reviewersEdited
// is true, the reviewers are marked as explicitly set for the final gate so
// later roster replans keep them.
func (d *Draft) SetFinal(worker Role, reviewers []Role, reviewersEdited bool) {
	if d.final == nil {
		return
	}
	if worker != d.final.Worker {
		d.finalWorkerEdited = true
		d.finalWorkerFromRun = false
		d.final.WorkerSource = ""
		d.final.WorkerReason = ""
	}
	d.final.Worker = worker
	d.final.Reviewers = append([]Role(nil), reviewers...)
	if reviewersEdited {
		d.final.ReviewersFrom = FinalReviewersFromFinal
	}
}

// SetTeams sets the parallel team count, clamped to [1, TeamLimit()] when a
// parallel group exists.
func (d *Draft) SetTeams(n int) {
	if n < 1 {
		n = 1
	}
	if limit := d.TeamLimit(); limit > 0 && (d.fromResume || d.choice.Style != StyleSingle) {
		n = min(n, limit)
	}
	d.teams = n
}

// MaxRounds returns the run's round budget.
func (d *Draft) MaxRounds() int {
	return d.maxRounds
}

// SetMaxRounds sets the run's round budget (at least 1). When the final gate
// has not been given its own round budget, it tracks the run's budget.
func (d *Draft) SetMaxRounds(n int) {
	if n < 1 {
		n = 1
	}
	prev := d.maxRounds
	d.maxRounds = n
	d.roles.MaxRounds = n
	if d.final != nil && !d.finalMaxRoundsEdited && (d.final.MaxRounds < 1 || d.final.MaxRounds == prev) {
		d.final.MaxRounds = n
	}
}

// FinalMaxRounds returns the final gate's round budget, falling back to the
// run's budget, or zero when the gate is off.
func (d *Draft) FinalMaxRounds() int {
	if d.final == nil {
		return 0
	}
	if d.final.MaxRounds > 0 {
		return d.final.MaxRounds
	}
	return d.maxRounds
}

// SetFinalMaxRounds sets the final gate's round budget (at least 1).
func (d *Draft) SetFinalMaxRounds(n int) {
	if d.final == nil {
		return
	}
	if n < 1 {
		n = 1
	}
	d.final.MaxRounds = n
	d.finalMaxRoundsEdited = true
}

// Roster returns a copy of the per-phase lineups, or nil when not planning per
// phase.
func (d *Draft) Roster() []PhaseLineup {
	if !d.planning {
		return nil
	}
	return CloneLineups(d.roster)
}

// Final returns a copy of the final gate lineup, or nil when the gate is off.
func (d *Draft) Final() *FinalLineup {
	if d.final == nil {
		return nil
	}
	f := d.final.Clone()
	return &f
}

// Pair returns a copy of the run's pair, or nil when no pair applies.
func (d *Draft) Pair() *PairRecord {
	if d.pair == nil {
		return nil
	}
	pair := d.pair.Clone()
	return &pair
}

// Lineup returns the effective roles for phase, with default cadence and the
// run's round budget applied.
func (d *Draft) Lineup(phase int) Roles {
	maxRounds := d.maxRounds
	if d.planning {
		if lineup, ok := FindLineup(d.roster, phase); ok {
			roles := lineup.Roles(maxRounds)
			if roles.Cadence == "" {
				roles.Cadence = d.defaultCadence()
			}
			return roles
		}
	}
	roles := d.roles
	roles.Reviewers = append([]Role(nil), roles.Reviewers...)
	if roles.Cadence == "" {
		roles.Cadence = d.defaultCadence()
	}
	roles.MaxRounds = maxRounds
	return roles
}

// Result validates the draft and returns the run setup for current phase.
func (d *Draft) Result(current int) (DraftResult, error) {
	if d.finalErr != nil {
		return DraftResult{}, d.finalErr
	}
	maxRounds := d.maxRounds
	if d.planning {
		if err := ValidateLineups(maxRounds, d.roster); err != nil {
			return DraftResult{}, err
		}
	}
	result := d.roles
	result.MaxRounds = maxRounds
	if d.planning {
		if lineup, ok := FindLineup(d.roster, current); ok {
			result = lineup.Roles(maxRounds)
		} else if len(d.phases) > 0 {
			if lineup, ok := FindLineup(d.roster, d.phases[0].Number); ok {
				result = lineup.Roles(maxRounds)
			}
		}
	}
	result.Reviewers = append([]Role(nil), result.Reviewers...)
	if err := result.Validate(); err != nil {
		return DraftResult{}, err
	}
	var finalOut *FinalLineup
	if d.final != nil {
		final := d.final.Clone()
		if final.MaxRounds < 1 {
			final.MaxRounds = maxRounds
		}
		finalRoles := Roles{
			Worker:    final.Worker,
			Reviewers: append([]Role(nil), final.Reviewers...),
			MaxRounds: final.MaxRounds,
		}
		if err := finalRoles.Validate(); err != nil {
			return DraftResult{}, fmt.Errorf("final gate: %w", err)
		}
		finalOut = &final
	}
	teams := d.teams
	if !d.fromResume && d.choice.Style == StyleSingle {
		teams = 0
	}
	style := d.choice.Style
	profile := d.choice.Profile
	var planOut *ResumePlan
	if d.fromResume && d.plan != nil {
		style = StyleOrchestrated
		plan := *d.plan
		plan.Roles = result
		plan.Final = finalOut
		plan.Teams = teams
		if d.planning {
			plan.Roster = d.Roster()
		} else {
			plan.Roster = CloneLineups(d.plan.Roster)
		}
		planOut = &plan
	}
	return DraftResult{
		Style:   style,
		Profile: profile,
		Roles:   result,
		Roster:  d.Roster(),
		Final:   finalOut,
		Pair:    d.Pair(),
		Teams:   teams,
		Plan:    planOut,
	}, nil
}

func (d *Draft) initRoster(initial []PhaseLineup) {
	d.roster = CloneLineups(initial)
	plan := cadencePlanFor(d.choice.cfg, d.choice.origins, d.choice.brief)
	inherited := d.roles
	if inherited.Cadence == "" {
		inherited.Cadence = d.defaultCadence()
	}
	for _, phase := range d.phases {
		if entry, ok := FindLineup(d.roster, phase.Number); ok {
			inherited = entry.Roles(d.maxRounds)
			if inherited.Cadence == "" {
				inherited.Cadence = d.defaultCadence()
			}
			continue
		}
		lineup := inherited.ForPhase(phase.Number, phase.Name)
		applyCadenceChoice(&lineup, plan[phase.Number])
		d.roster = append(d.roster, lineup)
	}
}

func (d *Draft) defaultCadence() string {
	if d.fromResume {
		if d.plan.Roles.Cadence != "" {
			return d.plan.Roles.Cadence
		}
		return config.CadenceChange
	}
	if d.choice.Roles.Cadence != "" {
		return d.choice.Roles.Cadence
	}
	return config.CadenceChange
}

func (d *Draft) activeRoster() []PhaseLineup {
	if d.planning {
		return d.roster
	}
	return []PhaseLineup{d.roles.ForPhase(1, "")}
}

func (d *Draft) finalWorkerMatchesLast(worker Role) bool {
	if worker.IsZero() {
		return false
	}
	last, ok := d.lastApplicableLineup()
	return ok && last.Worker == worker
}

func (d *Draft) lastApplicableLineup() (PhaseLineup, bool) {
	if d.planning {
		if last, ok := lastTaskPhase(d.phases); ok {
			if lineup, ok := FindLineup(d.roster, last.Number); ok {
				return lineup, true
			}
		}
	}
	return LastLineup(d.activeRoster())
}

func (d *Draft) planFinal() (*FinalLineup, error) {
	if d.choice.Style == StyleSingle {
		return nil, nil
	}
	if d.choice.canPlanFinal {
		return d.choice.PlanFinal(d.activeRoster())
	}
	if d.choice.Final != nil {
		final := d.choice.Final.Clone()
		return &final, nil
	}
	return nil, nil
}

func (d *Draft) recomputeFinalAfterEdit(runEdit bool) {
	if d.fromResume {
		d.recomputeResumeFinal(runEdit)
		return
	}
	if d.choice.Style == StyleSingle {
		d.final = nil
		d.finalWorkerEdited = false
		d.finalErr = nil
		return
	}
	planned, err := d.planFinal()
	if err != nil {
		d.finalErr = err
		return
	}
	d.finalErr = nil
	if planned == nil {
		d.final = nil
		d.finalWorkerEdited = false
		return
	}
	final := planned.Clone()
	if d.final != nil {
		if d.final.ReviewersFrom != FinalReviewersFromRun &&
			d.final.ReviewersFrom != FinalReviewersFromPair {
			final.Reviewers = append([]Role(nil), d.final.Reviewers...)
			final.ReviewersFrom = d.final.ReviewersFrom
		}
		if d.finalWorkerEdited {
			final.Worker = d.final.Worker
			final.MaxRounds = d.final.MaxRounds
			final.WorkerSource = ""
			final.WorkerReason = ""
		} else if d.finalMaxRoundsEdited {
			final.MaxRounds = d.final.MaxRounds
		}
	}
	d.final = &final
}

// recomputeResumeFinal keeps a resumed gate exactly as saved until a run-wide
// edit. Then an inherited reviewer list and worker follow the last task phase,
// while an explicitly edited or configured lineup stays pinned.
func (d *Draft) recomputeResumeFinal(runEdit bool) {
	if !runEdit || d.final == nil {
		return
	}
	final := d.final.Clone()
	if last, ok := d.lastApplicableLineup(); ok {
		lastRoles := last.Roles(d.maxRounds)
		if final.ReviewersFrom != FinalReviewersFromFinal {
			final.Reviewers = append([]Role(nil), lastRoles.Reviewers...)
			if final.ReviewersFrom != FinalReviewersFromPair {
				final.ReviewersFrom = FinalReviewersFromRun
			}
		}
		if d.finalWorkerFromRun && !d.finalWorkerEdited {
			final.Worker = lastRoles.Worker
		}
	}
	d.final = &final
}
