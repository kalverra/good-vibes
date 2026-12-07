// Package interview holds the plain questions the scaffold and the guided flow
// ask a person. It turns an answer into document text and reports which
// questions are still open. It never writes a file and decides no flow rules.
package interview

import (
	"errors"
	"fmt"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/lens"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// PickKind names a front matter value chosen from a list instead of typed as
// YAML.
type PickKind int

// The front matter values the guided flow picks from a list.
const (
	PickNone PickKind = iota
	PickArea
	PickAmends
	PickDependsOn
	PickTickets
)

// Question is one plain question the flow asks. A labeled question lands as a
// bold paragraph inside a shared section; a question with no label owns its
// whole section.
type Question struct {
	// ID is the stable key for the question, such as "context" or "why-now".
	ID string
	// Section is the docshape heading the answer lands under.
	Section string
	// Label is the bold lead-in inside a shared section, empty when the answer
	// is the whole section.
	Label string
	// Ask is the plain question.
	Ask string
	// Example is one short example answer.
	Example string
	// Pick names a front matter value chosen from a list. A pick question has
	// no section text.
	Pick PickKind
}

// ProposalQuestions returns the questions a proposal asks, in the order the
// guided flow asks them. Lens questions follow the standard ones in name
// order.
func ProposalQuestions(lenses lens.Set) []Question {
	questions := []Question{
		{
			ID:      "context",
			Section: docshape.Context,
			Ask:     "What happens today, and why does it hurt? Who hits it, and how often?",
			Example: "Every client shares one limit, so one noisy client can starve the rest.",
		},
		{
			ID:      "why-now",
			Section: docshape.Goals,
			Label:   "Why now",
			Ask:     "Why is this worth doing now?",
			Example: "Questions about throttling doubled last month.",
		},
		{
			ID:      "goals",
			Section: docshape.Goals,
			Label:   "Goals",
			Ask:     "What does done look like? Name what you could check.",
			Example: "Each client gets its own limit and a 429 with a retry time.",
		},
		{
			ID:      "non-goals",
			Section: docshape.Goals,
			Label:   "Non-goals",
			Ask:     "What is out of scope, even if it seems related?",
			Example: "Per-endpoint limits can wait.",
		},
		{
			ID:      "direction",
			Section: docshape.Decision,
			Ask:     "Which way will you go, and why not the obvious alternative?",
			Example: "A token bucket per client, because a fixed window lets bursts through at the boundary.",
		},
		{ID: "area", Pick: PickArea},
		{ID: "amends", Pick: PickAmends},
		{ID: "depends-on", Pick: PickDependsOn},
		{ID: "tickets", Pick: PickTickets},
	}
	return appendLensQuestions(questions, lenses, lens.StageProposal)
}

// KeyDecisionQuestions returns the design's Key decisions questions, in the
// order the guided flow asks them. Design lens questions follow in name order.
func KeyDecisionQuestions(lenses lens.Set) []Question {
	questions := []Question{
		{
			ID:      "approach",
			Section: docshape.KeyDecisions,
			Label:   "Approach",
			Ask:     "What approach did you choose, and what did you rule out?",
			Example: "A token bucket keyed by client id, because a fixed window lets bursts through at the boundary.",
		},
		{
			ID:      "touches",
			Section: docshape.KeyDecisions,
			Label:   "Touches",
			Ask:     "Which parts of the system does it change, and what must not change?",
			Example: "The API middleware and the config; the response shape stays the same.",
		},
		{
			ID:      "done-when",
			Section: docshape.KeyDecisions,
			Label:   "Done when",
			Ask:     "How will we know it works, beyond the tests passing?",
			Example: "A noisy client is throttled while its neighbor stays under the limit.",
		},
	}
	return appendLensQuestions(questions, lenses, lens.StageDesign)
}

// appendLensQuestions adds one whole-section question per lens in name order.
func appendLensQuestions(questions []Question, lenses lens.Set, stage lens.Stage) []Question {
	for _, section := range lenses.Sections(stage) {
		questions = append(questions, Question{
			ID:      "lens-" + slugify(section.Title),
			Section: section.Title,
			Ask:     section.Guidance,
		})
	}
	return questions
}

// QuestionHints renders the HTML-comment hint text for each section the
// questions answer. A shared section lists every question that lands under it.
func QuestionHints(questions []Question) map[string]string {
	hints := make(map[string]string)
	for _, question := range questions {
		if question.Section == "" {
			continue
		}
		hints[question.Section] = strings.TrimSpace(
			hints[question.Section] + "\n" + questionHint(question),
		)
	}
	return hints
}

// questionHint renders one question as hint text: the label when it has one,
// the question, and a short example.
func questionHint(question Question) string {
	line := question.Ask
	if question.Label != "" {
		line = question.Label + ": " + question.Ask
	}
	if question.Example != "" {
		line += " For example: " + question.Example
	}
	return line
}

// Pending returns the questions that still need an answer, in order. A
// whole-section question is open while its section holds only comments. A
// labeled question is open while its section is empty, or while the section
// holds labeled answers but not this one. Any prose without labels counts as
// an answer, so a person or agent who writes a section by hand is not asked
// again. Front matter picks are left to the caller, which knows the declared
// lists.
func Pending(document string, questions []Question) []Question {
	var pending []Question
	for _, question := range questions {
		if question.Pick != PickNone || question.Section == "" {
			continue
		}
		body, ok := sectionBody(document, question.Section)
		if !ok || docshape.Empty(body) {
			pending = append(pending, question)
			continue
		}
		if question.Label == "" {
			continue
		}
		if hasAnyLabel(body) && !hasParagraphLabel(body, question.Label) {
			pending = append(pending, question)
		}
	}
	return pending
}

// Fill writes one answer into the document and returns the new document. A
// whole-section answer replaces the section's body and drops its hint. A
// labeled answer replaces an existing paragraph with the same label or appends
// a new one, and drops the hint once the first answer lands. A pick rewrites
// only its own front matter key through the normalizers the commands use.
func Fill(document string, question Question, answer string) (string, error) {
	answer = strings.TrimSpace(answer)
	if answer == "" {
		return document, nil
	}
	if question.Pick != PickNone {
		return fillPick(document, question, answer)
	}
	heading, body, ok := findSection(document, question.Section)
	if !ok {
		heading = question.Section
		body = ""
	}
	var content string
	if question.Label == "" {
		content = answer
	} else {
		content = withLabeledAnswer(body, question.Label, answer)
	}
	newSection := "## " + heading + "\n\n" + content
	return markdown.ReplaceSection(document, heading, newSection), nil
}

// fillPick validates an answer and rewrites only the pick's front matter key.
func fillPick(document string, question Question, answer string) (string, error) {
	switch question.Pick {
	case PickArea:
		if !config.ValidAreaName(answer) {
			return "", fmt.Errorf("area %q must use lowercase letters, digits, and hyphens", answer)
		}
		return setFrontMatter(document, "area", answer)
	case PickAmends:
		return setFrontMatter(document, "amends", inlineList(change.NormalizeAmends([]string{answer})))
	case PickDependsOn:
		slugs, err := change.NormalizeDependsOn(splitList(answer))
		if err != nil {
			return "", fmt.Errorf("depends_on: %w", err)
		}
		return setFrontMatter(document, "depends_on", inlineList(slugs))
	case PickTickets:
		refs, err := change.NormalizeTickets(splitList(answer))
		if err != nil {
			return "", fmt.Errorf("tickets: %w", err)
		}
		return setFrontMatter(document, "tickets", inlineList(refs))
	case PickNone:
	}
	return "", fmt.Errorf("question %q has no pick kind", question.ID)
}

// withLabeledAnswer writes the bold label paragraph into a section body,
// replacing the paragraph with the same label when one exists.
func withLabeledAnswer(body, label, answer string) string {
	paragraph := "**" + label + ":** " + answer
	paragraphs := labeledParagraphs(body)
	for i, existing := range paragraphs {
		if hasLabel(existing, label) {
			paragraphs[i] = paragraph
			return strings.Join(paragraphs, "\n\n")
		}
	}
	plain := strings.TrimSpace(docshape.StripHints(body))
	if plain == "" {
		return paragraph
	}
	return plain + "\n\n" + paragraph
}

// labeledParagraphs splits a section body into paragraphs with hints stripped
// and empty paragraphs dropped.
func labeledParagraphs(body string) []string {
	text := strings.TrimSpace(docshape.StripHints(body))
	if text == "" {
		return nil
	}
	var paragraphs []string
	for block := range strings.SplitSeq(text, "\n\n") {
		block = strings.TrimSpace(block)
		if block != "" {
			paragraphs = append(paragraphs, block)
		}
	}
	return paragraphs
}

// hasLabel reports whether a paragraph starts with the question's bold label.
func hasLabel(paragraph, label string) bool {
	return strings.HasPrefix(strings.TrimSpace(paragraph), "**"+label+":**")
}

// hasParagraphLabel reports whether any paragraph in a section body carries
// the question's bold label.
func hasParagraphLabel(body, label string) bool {
	for _, paragraph := range labeledParagraphs(body) {
		if hasLabel(paragraph, label) {
			return true
		}
	}
	return false
}

// hasAnyLabel reports whether a section body holds at least one bold labeled
// answer. Plain prose counts as no labeled answer.
func hasAnyLabel(body string) bool {
	for _, paragraph := range labeledParagraphs(body) {
		paragraph = strings.TrimSpace(paragraph)
		if strings.HasPrefix(paragraph, "**") && strings.Contains(paragraph, ":**") {
			return true
		}
	}
	return false
}

// sectionBody finds the first heading that satisfies a section, including the
// Goals alias.
func sectionBody(document, section string) (string, bool) {
	for _, heading := range docshape.Headings(section) {
		if body, ok := markdown.SectionBody(document, heading); ok {
			return body, true
		}
	}
	return "", false
}

// findSection returns the heading that satisfies a section and its body.
func findSection(document, section string) (heading, body string, ok bool) {
	for _, name := range docshape.Headings(section) {
		if body, found := markdown.SectionBody(document, name); found {
			return name, body, true
		}
	}
	return "", "", false
}

// setFrontMatter replaces one top-level key in the document front matter and
// leaves every other line alone.
func setFrontMatter(document, key, value string) (string, error) {
	header, body, ok := frontmatter.Split([]byte(document))
	if !ok {
		return "", errors.New("document has no front matter")
	}
	header = setHeaderKey(header, key, value)
	return string(frontmatter.Join(header, body)), nil
}

// setHeaderKey rewrites one top-level YAML key and drops any indented block
// lines that belonged to it.
func setHeaderKey(header []byte, key, value string) []byte {
	lines := strings.Split(strings.TrimSuffix(string(header), "\n"), "\n")
	prefix := key + ":"
	replaced := false
	out := make([]string, 0, len(lines)+1)
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if !replaced && strings.HasPrefix(line, prefix) {
			out = append(out, prefix+" "+value)
			replaced = true
			for i+1 < len(lines) && isContinuation(lines[i+1]) {
				i++
			}
			continue
		}
		out = append(out, line)
	}
	if !replaced {
		out = append(out, prefix+" "+value)
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

// isContinuation reports whether a line indents under a YAML key.
func isContinuation(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

// inlineList renders a YAML flow list, or an empty list.
func inlineList(values []string) string {
	return "[" + strings.Join(values, ", ") + "]"
}

// splitList splits a comma-separated answer and drops blank entries.
func splitList(answer string) []string {
	var values []string
	for value := range strings.SplitSeq(answer, ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

// slugify turns a lens title into a question id fragment.
func slugify(text string) string {
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(text) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			builder.WriteRune(r)
			lastDash = false
		default:
			if builder.Len() > 0 && !lastDash {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if slug == "" {
		return "section"
	}
	return slug
}
