package orchestrate

import (
	"github.com/kalverra/good-vibes/internal/change"
)

// setPhaseNames records the design's phase names for display events. The run
// view owns progress and spend; a Herdr event still needs the phase name.
func (r *runner) setPhaseNames(todo *change.Todo) {
	names := make(map[int]string, len(todo.Phases))
	for _, phase := range todo.Phases {
		names[phase.Number] = phase.Name
	}
	r.eventMu.Lock()
	r.phaseNames = names
	r.eventMu.Unlock()
}

// phaseName returns a phase's display name, or "" when the design has not named
// the phase. Callers hold eventMu.
func (r *runner) phaseName(number int) string {
	name, ok := r.phaseNames[number]
	if !ok {
		return ""
	}
	return displayPhaseName(change.Phase{Number: number, Name: name})
}
