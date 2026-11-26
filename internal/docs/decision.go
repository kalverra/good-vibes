package docs

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
)

// Section is one heading and its body, in document order.
type Section struct {
	Heading string
	Body    string
}

// Decision is an ADR to render.
type Decision struct {
	ID       string
	Title    string
	Area     string
	Touched  []string
	Related  []string
	Replaces []string
	Closed   string
	Tickets  []string
	BuildsOn []string
	Sections []Section
}

// RenderDecision renders an ADR: standard front matter, a title, then the
// sections in order. The summary is the first sentence of the Decision section.
func RenderDecision(d Decision) ([]byte, error) {
	title := d.Title
	if title == "" {
		title = d.ID
	}
	meta := FrontMatter{
		ID:       d.ID,
		Title:    title,
		Type:     "decision",
		Summary:  decisionSummary(d, title),
		Area:     d.Area,
		Touched:  d.Touched,
		Related:  d.Related,
		Replaces: d.Replaces,
		Closed:   d.Closed,
		Tickets:  d.Tickets,
		BuildsOn: d.BuildsOn,
	}
	header, err := yaml.Marshal(meta)
	if err != nil {
		return nil, fmt.Errorf("encode ADR front matter: %w", err)
	}
	var body strings.Builder
	fmt.Fprintf(&body, "# %s\n", title)
	for _, section := range d.Sections {
		fmt.Fprintf(&body, "\n## %s\n\n%s\n", section.Heading, strings.TrimSpace(section.Body))
	}
	return frontmatter.Join(header, []byte(body.String())), nil
}

// decisionSummary uses the first sentence of the Decision section, or the
// title when that section is empty or its sentence fails the summary rule.
func decisionSummary(d Decision, title string) string {
	for _, section := range d.Sections {
		if strings.EqualFold(section.Heading, "Decision") {
			return DecisionSummary(section.Body, title, DefaultSummaryMax)
		}
	}
	return title
}

// DecisionSummary returns the summary for an ADR whose Decision section is
// body: its first sentence, or the title when that sentence fails
// summaryProblem at limit. RenderDecision has no config, so it calls this with
// DefaultSummaryMax; a project with a lower cap lints the new ADR and edits one
// line.
func DecisionSummary(body, title string, limit int) string {
	if summary := FirstSentence(body); summary != "" && summaryProblem(summary, limit) == "" {
		return summary
	}
	return title
}

// FirstSentence returns the first sentence of the prose outside code fences,
// with whitespace collapsed so it fits in front matter. A decision often opens
// with a diagram, which must not become the summary.
func FirstSentence(text string) string {
	flat := strings.Join(strings.Fields(stripFences(text)), " ")
	if i := strings.Index(flat, ". "); i >= 0 {
		return flat[:i+1]
	}
	return flat
}

// stripFences removes fenced code blocks and keeps the prose around them.
func stripFences(text string) string {
	var prose strings.Builder
	var fence string
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```"), strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		default:
			prose.WriteString(line)
			prose.WriteByte('\n')
		}
	}
	return prose.String()
}
