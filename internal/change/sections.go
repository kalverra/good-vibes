package change

// Section headings shared by proposals, close-outs, ADRs, run summaries, and
// PR bodies. A heading means the same section everywhere, so the ADR that
// `done` renders and the record that `pr-body` reads cannot drift apart.
const (
	// SectionContext is the problem the change answers.
	SectionContext = "Context"
	// SectionGoals is what the change does and does not do.
	SectionGoals = "Goals and non-goals"
	// SectionGoalsAlias is the accepted older name for SectionGoals.
	SectionGoalsAlias = "Goals"
	// SectionDecision is what the change does and why.
	SectionDecision = "Decision"
	// SectionOverview is the close-out's account of what shipped.
	SectionOverview = "Overview"
	// SectionConsequences is the close-out's account of what got easier or
	// harder.
	SectionConsequences = "Consequences"
	// SectionAlternatives is the close-out's account of other options.
	SectionAlternatives = "Alternatives considered"
	// SectionImplementationNotes is the close-out's account of the work itself.
	SectionImplementationNotes = "Implementation notes"
	// SectionFollowUps is the close-out's list of work left for later.
	SectionFollowUps = "Follow-ups"
	// SummaryPhasesHeading is the run summary section that lists what landed,
	// phase by phase.
	SummaryPhasesHeading = "Phases"
	// SummaryDocsHeading is the run summary section `done` carries into the ADR.
	SummaryDocsHeading = "Docs checked"
)
