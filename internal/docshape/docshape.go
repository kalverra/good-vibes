// Package docshape names the headings the change flow writes and reads.
//
// It is a leaf: it imports only the standard library, so config and docs can
// share the same names without a cycle. It does not parse markdown.
package docshape

import (
	"regexp"
	"strings"
)

// htmlComment matches one closed HTML comment, across lines.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// Section headings the flow writes and reads.
const (
	// Context is the problem the change answers.
	Context = "Context"
	// Goals is what the change does and does not do.
	Goals = "Goals and non-goals"
	// GoalsAlias is the accepted older name for Goals.
	GoalsAlias = "Goals"
	// Decision is what the change does and why.
	Decision = "Decision"
	// KeyDecisions is the design section holding the choices a person makes.
	KeyDecisions = "Key decisions"
	// Approach is how the design carries the decision out.
	Approach = "Approach"
	// Verification is how the work is proven.
	Verification = "Verification"
	// Risks is what could go wrong.
	Risks = "Risks"
	// TODO is the design's ordered phase list.
	TODO = "TODO"
	// Reviews is the design's review record.
	Reviews = "Reviews"
	// Overview is the close-out's account of what shipped.
	Overview = "Overview"
	// Consequences is the close-out's account of what got easier or harder.
	Consequences = "Consequences"
	// Alternatives is the close-out's account of other options.
	Alternatives = "Alternatives considered"
	// ImplementationNotes is the close-out's account of the work itself.
	ImplementationNotes = "Implementation notes"
	// FollowUps is the close-out's list of work left for later.
	FollowUps = "Follow-ups"
	// SummaryPhases is the run summary section that lists what landed, phase
	// by phase.
	SummaryPhases = "Phases"
	// SummaryDocsChecked is the run summary section `done` carries into the
	// ADR.
	SummaryDocsChecked = "Docs checked"
	// HandoffDone is the handoff section that lists what landed.
	HandoffDone = "Done"
)

// StarterPhase and StarterTask are the scaffold text a rendered design TODO
// carries until an author replaces it with a real phase and task.
const (
	StarterPhase = "Name the first phase"
	StarterTask  = "Describe the first task"
)

// ProposalSections returns the sections every proposal must have, in order.
func ProposalSections() []string {
	return []string{Context, Goals, Decision}
}

// DesignSections returns the sections every design must have, in order.
func DesignSections() []string {
	return []string{KeyDecisions, Context, Approach, Verification, Risks, TODO}
}

// CloseoutSections returns the sections every close-out must have, in order.
func CloseoutSections() []string {
	return []string{Overview, Consequences, Alternatives, ImplementationNotes, FollowUps}
}

// Headings returns the headings that satisfy a section: Goals gives
// {Goals, GoalsAlias}; any other name gives {name}.
func Headings(section string) []string {
	if section == Goals {
		return []string{Goals, GoalsAlias}
	}
	return []string{section}
}

// IsStandardProposal reports whether a heading is a proposal section or its
// alias, ignoring case.
func IsStandardProposal(heading string) bool {
	for _, section := range ProposalSections() {
		for _, name := range Headings(section) {
			if strings.EqualFold(heading, name) {
				return true
			}
		}
	}
	return false
}

// StripHints drops every closed HTML comment and cuts at an unclosed "<!--".
// It does not trim.
func StripHints(body string) string {
	text := htmlComment.ReplaceAllString(body, "")
	if before, _, ok := strings.Cut(text, "<!--"); ok {
		return before
	}
	return text
}

// Empty reports whether a section body holds only comments and whitespace. A
// section still carrying the scaffold's guidance counts as empty, and an
// unclosed comment runs to the end of the section.
func Empty(section string) bool {
	return strings.TrimSpace(StripHints(section)) == ""
}

// FitsInHint reports whether text can sit inside a hint comment without
// ending it early.
func FitsInHint(text string) bool {
	return !strings.Contains(text, "-->")
}

// IsLensReserved reports whether a lens title collides with a flow heading,
// ignoring case: proposal, design, and close-out sections, GoalsAlias, Reviews,
// SummaryDocsChecked.
func IsLensReserved(title string) bool {
	names := ProposalSections()
	names = append(names, DesignSections()...)
	names = append(names, CloseoutSections()...)
	names = append(names, GoalsAlias, Reviews, SummaryDocsChecked)
	for _, name := range names {
		if strings.EqualFold(title, name) {
			return true
		}
	}
	return false
}
