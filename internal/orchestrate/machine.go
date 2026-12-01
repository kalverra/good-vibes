package orchestrate

// Machine is what this computer can run: the harnesses discovery probed, each
// role's exact model, and the models suggestions rank. The start plan and pair
// warnings read it through one port, so a test fake can stand in for the
// catalog.
type Machine interface {
	// PairHarnesses holds every probed harness. A harness absent from the
	// map was never probed, so no rule claims it is missing.
	PairHarnesses() map[string]PairHarness
	// ModelFor returns a role's exact model, or "" when it cannot tell.
	ModelFor(Role) string
	// PairCandidates are the installed models suggestions rank.
	PairCandidates() []PairCandidate
}

// machineFacts reads a machine's three facts once. A nil machine has no
// discovery data, no exact-model lookup, and no suggestions, so saved lineups
// are trusted and nothing is ranked.
func machineFacts(m Machine) (map[string]PairHarness, func(Role) string, []PairCandidate) {
	if m == nil {
		return nil, nil, nil
	}
	return m.PairHarnesses(), m.ModelFor, m.PairCandidates()
}
