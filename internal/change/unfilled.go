package change

import (
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// UnfilledSections names each core section present in body whose text, with
// guidance comments stripped, is empty. A missing section is not reported here;
// check already reports it.
func (p *Proposal) UnfilledSections() []string {
	return unfilledSections(p.Body, docshape.ProposalSections())
}

// UnfilledSections names each core section present in the design whose text,
// with guidance comments stripped, is empty. TODO is skipped because its
// phases are never comment-only; StarterTodo covers it instead. A missing
// section is not reported here; check already reports it.
func (d *Design) UnfilledSections() []string {
	sections := make([]string, 0, len(docshape.DesignSections()))
	for _, section := range docshape.DesignSections() {
		if section != docshape.TODO {
			sections = append(sections, section)
		}
	}
	return unfilledSections(d.Body, sections)
}

// StarterTodo reports whether the TODO still holds the scaffold's starter
// phase name or starter task text.
func (t *Todo) StarterTodo() bool {
	for _, phase := range t.Phases {
		if starterPhaseName(phase) == docshape.StarterPhase {
			return true
		}
		for _, task := range phase.Tasks {
			if strings.TrimSpace(task.Text) == docshape.StarterTask {
				return true
			}
		}
	}
	return false
}

// starterPhaseName drops the phase heading's "Phase N:" prefix, so the starter
// text can be compared whatever number the heading wrote.
func starterPhaseName(phase Phase) string {
	name := strings.TrimSpace(phase.Name)
	rest, ok := strings.CutPrefix(name, "Phase ")
	if !ok {
		return name
	}
	digits := 0
	for digits < len(rest) && rest[digits] >= '0' && rest[digits] <= '9' {
		digits++
	}
	if digits == 0 || digits >= len(rest) || rest[digits] != ':' {
		return name
	}
	return strings.TrimSpace(rest[digits+1:])
}

// UnfilledError renders the one refusal accept, design, and implement share.
// It returns nil when there is nothing unfilled.
func UnfilledError(path string, sections []string, starter bool) error {
	var parts []string
	if len(sections) > 0 {
		parts = append(parts, strings.Join(sections, ", "))
	}
	if starter {
		parts = append(parts, "TODO still holds the starter phase")
	}
	if len(parts) == 0 {
		return nil
	}
	return fmt.Errorf("%s is not filled in: %s", path, strings.Join(parts, "; "))
}

// unfilledSections walks the section list and reports each one whose body holds
// only comments. A section may be reachable under more than one heading, such
// as "Goals and non-goals" or its older "Goals" alias.
func unfilledSections(body string, sections []string) []string {
	var unfilled []string
	for _, section := range sections {
		text, ok := sectionBody(body, section)
		if ok && docshape.Empty(text) {
			unfilled = append(unfilled, section)
		}
	}
	return unfilled
}

// sectionBody finds the first heading that satisfies a section.
func sectionBody(body, section string) (string, bool) {
	for _, heading := range docshape.Headings(section) {
		if text, ok := markdown.SectionBody(body, heading); ok {
			return text, true
		}
	}
	return "", false
}
