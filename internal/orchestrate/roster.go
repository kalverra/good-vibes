package orchestrate

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// PhaseLineup is the worker and reviewers planned for one phase. It has no
// round budget because the run settings own that.
type PhaseLineup struct {
	Phase     int    `json:"phase"`
	PhaseName string `json:"phase_name,omitempty"`
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
	// Cadence is when this phase's reviewers run. An empty value uses the
	// run's default cadence.
	Cadence string `json:"cadence,omitempty"`
	// CadenceSource says where Cadence came from: edit, risk, config, or
	// suggested. Empty means the run's embedded default.
	CadenceSource string `json:"cadence_source,omitempty"`
	// CadenceReason explains a suggested cadence, such as "risk high,
	// complexity high".
	CadenceReason string `json:"cadence_reason,omitempty"`
	// Profile is the profile that prefilled this phase's lineup. It is display
	// data only; a run never reloads a profile from it.
	Profile string `json:"profile,omitempty"`
}

// Roles converts a lineup to a Roles with the run's round budget.
func (p PhaseLineup) Roles(maxRounds int) Roles {
	return Roles{
		Worker:    p.Worker,
		Reviewers: append([]Role(nil), p.Reviewers...),
		MaxRounds: maxRounds,
		Cadence:   p.Cadence,
	}
}

// ForPhase copies a lineup for one phase.
func (r Roles) ForPhase(phase int, name string) PhaseLineup {
	return PhaseLineup{
		Phase:     phase,
		PhaseName: name,
		Worker:    r.Worker,
		Reviewers: append([]Role(nil), r.Reviewers...),
		Cadence:   r.Cadence,
	}
}

// Validate checks a lineup with the run's invariants.
func (p PhaseLineup) Validate(maxRounds int) error {
	if p.Phase < 1 {
		return fmt.Errorf("phase lineup has phase %d; phases are numbered from 1", p.Phase)
	}
	if err := p.Roles(maxRounds).Validate(); err != nil {
		return fmt.Errorf("phase %d: %w", p.Phase, err)
	}
	return nil
}

// FindLineup returns the planned lineup for a phase.
func FindLineup(lineups []PhaseLineup, phase int) (PhaseLineup, bool) {
	for _, lineup := range lineups {
		if lineup.Phase == phase {
			return lineup, true
		}
	}
	return PhaseLineup{}, false
}

// SetLineup replaces a phase's lineup, appending when the phase is new. It
// preserves the existing name when the replacement has none.
func SetLineup(lineups []PhaseLineup, lineup PhaseLineup) []PhaseLineup {
	for i := range lineups {
		if lineups[i].Phase != lineup.Phase {
			continue
		}
		if lineup.PhaseName == "" {
			lineup.PhaseName = lineups[i].PhaseName
		}
		lineups[i] = lineup
		return lineups
	}
	return append(lineups, lineup)
}

// CloneLineups copies a roster, including every reviewer slice.
func CloneLineups(lineups []PhaseLineup) []PhaseLineup {
	if lineups == nil {
		return nil
	}
	out := make([]PhaseLineup, len(lineups))
	for i, lineup := range lineups {
		out[i] = lineup
		out[i].Reviewers = append([]Role(nil), lineup.Reviewers...)
	}
	return out
}

// ValidateLineups checks every phase and rejects duplicate phase numbers.
func ValidateLineups(maxRounds int, lineups []PhaseLineup) error {
	seen := make(map[int]bool, len(lineups))
	for _, lineup := range lineups {
		if seen[lineup.Phase] {
			return fmt.Errorf("phase %d appears twice in the roster", lineup.Phase)
		}
		seen[lineup.Phase] = true
		if err := lineup.Validate(maxRounds); err != nil {
			return err
		}
	}
	return nil
}

// NeedsFinalReview reports whether any phase defers its review to the end. An
// empty roster uses the default cadence for every phase.
func NeedsFinalReview(defaultCadence string, roster []PhaseLineup) bool {
	if len(roster) == 0 {
		return defaultCadence == config.CadenceChange
	}
	for _, lineup := range roster {
		cadence := lineup.Cadence
		if cadence == "" {
			cadence = defaultCadence
		}
		if cadence == config.CadenceChange {
			return true
		}
	}
	return false
}

// LastLineup returns the highest-numbered phase's lineup.
func LastLineup(lineups []PhaseLineup) (PhaseLineup, bool) {
	var last PhaseLineup
	found := false
	for _, lineup := range lineups {
		if !found || lineup.Phase > last.Phase {
			last = lineup
			found = true
		}
	}
	return last, found
}

// FinalFallback returns the reviewers of the last phase that defers its review
// to the end. The final gate uses them when implement.final.reviewers is unset,
// so the agents a person picked for a change phase also review the whole
// change. cadence is the run-wide review cadence; an empty roster falls back to
// the config's reviewers. It returns nil when no phase defers its review.
func FinalFallback(cadence string, cfg config.Config, roster []PhaseLineup) ([]Role, error) {
	if !NeedsFinalReview(cadence, roster) {
		return nil, nil
	}
	if len(roster) == 0 {
		roles, err := ResolveRoles(cfg)
		if err != nil {
			return nil, err
		}
		return roles.Reviewers, nil
	}
	last := 0
	var fallback []Role
	for _, lineup := range roster {
		phaseCadence := lineup.Cadence
		if phaseCadence == "" {
			phaseCadence = cadence
		}
		if phaseCadence != config.CadenceChange || len(lineup.Reviewers) == 0 || lineup.Phase < last {
			continue
		}
		last = lineup.Phase
		fallback = lineup.Reviewers
	}
	return append([]Role(nil), fallback...), nil
}

// PlanFinal resolves the final gate from config, the roster, and the last
// phase's lineup. cadence is the run-wide review cadence, so a resumed run
// plans from what it saved. The roster supplies fallback reviewers from the
// phases that defer their review, so the gate reviews with the agents the
// person picked. It returns nil when the gate has nothing to run: no verify, no
// final reviewers, and no fallback.
func PlanFinal(cfg config.Config, cadence string, roster []PhaseLineup, last Roles) (*FinalLineup, error) {
	fallback, err := FinalFallback(cadence, cfg, roster)
	if err != nil {
		return nil, err
	}
	if cfg.Implement.Final.Verify.Empty() &&
		len(cfg.Implement.Final.Reviewers) == 0 &&
		len(fallback) == 0 {
		return nil, nil
	}
	final, err := ResolveFinalRoles(cfg, last, fallback)
	if err != nil {
		return nil, err
	}
	return &FinalLineup{
		Worker:        final.Worker,
		Reviewers:     append([]Role(nil), final.Reviewers...),
		MaxRounds:     final.MaxRounds,
		ReviewersFrom: final.ReviewersFrom,
	}, nil
}

// CadenceLabel names when a phase's reviewers run. An empty or unknown value
// uses the run's default, change.
func CadenceLabel(cadence string) string {
	switch cadence {
	case config.CadencePhase:
		return "review per phase"
	case config.CadenceTask:
		return "review per task"
	default:
		return "final review"
	}
}

// ReviewLabel names when a phase is reviewed. A change-cadence phase with no
// reviewers and no final gate to fall back on gets no review at all.
func ReviewLabel(cadence string, hasReviewers bool) string {
	if (cadence == "" || cadence == config.CadenceChange) && !hasReviewers {
		return "no review"
	}
	return CadenceLabel(cadence)
}

// ReviewPlan says where review happens in a run: which phases review per phase
// or per task, and whether the final gate reviews. Status and the feed name it
// with ReviewLabel's labels: final review, review per phase, review per task,
// or no review.
type ReviewPlan struct {
	// Phases are the phases whose own reviewers run after the phase.
	Phases []int
	// Tasks are the phases whose own reviewers run after every task.
	Tasks []int
	// Total is the number of phases in the run.
	Total int
	// Final reports whether the final gate runs a reviewer.
	Final bool
}

// PlanReview computes where a run reviews. It follows ReviewLabel's rule: a
// phase is reviewed only when it has a reviewer. A change-cadence phase relies
// on the final gate's reviewers instead. An empty roster has no phases to
// review, though the final gate may still run.
func PlanReview(defaultCadence string, roster []PhaseLineup, final *FinalLineup) ReviewPlan {
	plan := ReviewPlan{
		Total: len(roster),
		Final: final != nil && len(final.Reviewers) > 0,
	}
	for _, lineup := range roster {
		if len(lineup.Reviewers) == 0 {
			continue
		}
		cadence := lineup.Cadence
		if cadence == "" {
			cadence = defaultCadence
		}
		switch cadence {
		case config.CadencePhase:
			plan.Phases = append(plan.Phases, lineup.Phase)
		case config.CadenceTask:
			plan.Tasks = append(plan.Tasks, lineup.Phase)
		}
	}
	slices.Sort(plan.Phases)
	slices.Sort(plan.Tasks)
	return plan
}

// None reports whether nothing reviews the run.
func (p ReviewPlan) None() bool {
	return len(p.Phases) == 0 && len(p.Tasks) == 0 && !p.Final
}

// LineupSummary renders a lineup on one line for print and status output. A
// change-cadence phase is reviewed at the end only when the final gate has a
// reviewer; its own reviewers do not run.
func LineupSummary(lineup PhaseLineup, hasFinalReviewers bool) string {
	worker := lineup.Worker.String()
	parts := []string{"worker " + worker}
	if lineup.Cadence == config.CadenceChange {
		parts = append(parts, ReviewLabel(lineup.Cadence, hasFinalReviewers))
		return strings.Join(append(parts, cadenceNote(lineup)...), "; ")
	}
	if len(lineup.Reviewers) == 0 {
		parts = append(parts, "reviewers none")
	} else {
		reviewers := make([]string, len(lineup.Reviewers))
		for i, reviewer := range lineup.Reviewers {
			reviewers[i] = reviewer.String()
		}
		parts = append(parts, "reviewers "+strings.Join(reviewers, ", "))
	}
	switch lineup.Cadence {
	case config.CadencePhase, config.CadenceTask:
		parts = append(parts, CadenceLabel(lineup.Cadence))
	}
	return strings.Join(append(parts, cadenceNote(lineup)...), "; ")
}

// cadenceNote words a suggested cadence for print, status, and the start
// screen. Every other source keeps the plain review label.
func cadenceNote(lineup PhaseLineup) []string {
	if lineup.CadenceSource != "suggested" || lineup.CadenceReason == "" {
		return nil
	}
	return []string{"suggested · " + lineup.CadenceReason}
}

// FinalWorkerNote words a suggested final worker for the start screen, print,
// and status. Every other source keeps the plain worker.
func FinalWorkerNote(final *FinalLineup) string {
	if final == nil || final.WorkerSource != FinalWorkerSourceSuggested || final.WorkerReason == "" {
		return ""
	}
	return "suggested · " + final.WorkerReason
}
