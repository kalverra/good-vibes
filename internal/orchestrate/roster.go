package orchestrate

import (
	"fmt"
	"strings"
)

// PhaseLineup is the worker and reviewers planned for one phase. It has no
// round budget because the mode owns that.
type PhaseLineup struct {
	Phase     int    `json:"phase"`
	PhaseName string `json:"phase_name,omitempty"`
	Worker    Role   `json:"worker"`
	Reviewers []Role `json:"reviewers,omitempty"`
}

// Roles converts a lineup to a Roles with the mode's round budget.
func (p PhaseLineup) Roles(maxRounds int) Roles {
	return Roles{
		Worker:    p.Worker,
		Reviewers: append([]Role(nil), p.Reviewers...),
		MaxRounds: maxRounds,
	}
}

// ForPhase copies a lineup for one phase.
func (r Roles) ForPhase(phase int, name string) PhaseLineup {
	return PhaseLineup{
		Phase:     phase,
		PhaseName: name,
		Worker:    r.Worker,
		Reviewers: append([]Role(nil), r.Reviewers...),
	}
}

// Validate checks a lineup with the mode's invariants.
func (p PhaseLineup) Validate(mode string, maxRounds int) error {
	if p.Phase < 1 {
		return fmt.Errorf("phase lineup has phase %d; phases are numbered from 1", p.Phase)
	}
	if err := p.Roles(maxRounds).Validate(mode); err != nil {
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
func ValidateLineups(mode string, maxRounds int, lineups []PhaseLineup) error {
	seen := make(map[int]bool, len(lineups))
	for _, lineup := range lineups {
		if seen[lineup.Phase] {
			return fmt.Errorf("phase %d appears twice in the roster", lineup.Phase)
		}
		seen[lineup.Phase] = true
		if err := lineup.Validate(mode, maxRounds); err != nil {
			return err
		}
	}
	return nil
}

// LineupSummary renders a lineup on one line for print and status output.
func LineupSummary(lineup PhaseLineup) string {
	worker := lineup.Worker.String()
	if len(lineup.Reviewers) == 0 {
		return "worker " + worker + "; reviewers none"
	}
	reviewers := make([]string, len(lineup.Reviewers))
	for i, reviewer := range lineup.Reviewers {
		reviewers[i] = reviewer.String()
	}
	return "worker " + worker + "; reviewers " + strings.Join(reviewers, ", ")
}
