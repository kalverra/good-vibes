package docs

import (
	"fmt"
	"strings"
	"time"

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
	Sections []Section
	Date     time.Time
}

// RenderDecision renders an ADR: standard front matter, a title, then the
// sections in order. The summary is the first sentence of the Decision section.
func RenderDecision(d Decision) ([]byte, error) {
	title := d.Title
	if title == "" {
		title = d.ID
	}
	meta := FrontMatter{
		ID:           d.ID,
		Title:        title,
		Type:         "decision",
		Summary:      decisionSummary(d, title),
		LastVerified: d.Date.Format(DateLayout),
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
// title when that section is empty.
func decisionSummary(d Decision, title string) string {
	for _, section := range d.Sections {
		if !strings.EqualFold(section.Heading, "Decision") {
			continue
		}
		if summary := FirstSentence(section.Body); summary != "" {
			return summary
		}
	}
	return title
}

// FirstSentence returns the first sentence of a paragraph, with whitespace
// collapsed so it fits in front matter.
func FirstSentence(text string) string {
	flat := strings.Join(strings.Fields(text), " ")
	if i := strings.Index(flat, ". "); i >= 0 {
		return flat[:i+1]
	}
	return flat
}
