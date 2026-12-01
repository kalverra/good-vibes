package orchestrate

// fakeMachine is a test Machine: the probed harnesses, each role's exact
// model, and the candidates suggestions rank. A role missing from models falls
// back to its saved exact model, the way the catalog treats a configured model.
type fakeMachine struct {
	harnesses  map[string]PairHarness
	models     map[Role]string
	candidates []PairCandidate
}

func (m fakeMachine) PairHarnesses() map[string]PairHarness { return m.harnesses }

func (m fakeMachine) ModelFor(role Role) string {
	if model, ok := m.models[role]; ok {
		return model
	}
	return role.Model
}

func (m fakeMachine) PairCandidates() []PairCandidate { return m.candidates }
