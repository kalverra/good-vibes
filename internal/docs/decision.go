package docs

import (
	"fmt"
	"strings"
	"unicode"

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
	ID    string
	Title string
	// Summary overrides the first sentence of the Decision section. A supplied
	// summary that fails the summary rule falls back to the title.
	Summary  string
	Area     string
	Touched  []string
	Related  []string
	Replaces []string
	Closed   string
	Tickets  []string
	BuildsOn []string
	// Breaking is one sentence on a breaking change: what broke and what to do.
	Breaking string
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
		Type:     DecisionType,
		Summary:  decisionSummary(d, title),
		Area:     d.Area,
		Touched:  d.Touched,
		Related:  d.Related,
		Replaces: d.Replaces,
		Closed:   d.Closed,
		Tickets:  d.Tickets,
		BuildsOn: d.BuildsOn,
		Breaking: d.Breaking,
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

// decisionSummary uses the supplied summary when the proposal gives one, and
// otherwise the first sentence of the Decision section. The title is the
// fallback when neither passes the summary rule.
func decisionSummary(d Decision, title string) string {
	if summary := strings.TrimSpace(d.Summary); summary != "" {
		if summaryProblem(summary, DefaultSummaryMax) == "" {
			return summary
		}
		return title
	}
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
// with a diagram, which must not become the summary. A dot after a list marker
// that follows a colon is not a sentence end, so "ADRs: 1. Foo" stays whole
// until a real sentence ends. A number or single letter that ends a sentence,
// as in "Cap retries at 3.", still ends it.
func FirstSentence(text string) string {
	flat := strings.Join(strings.Fields(stripFences(text)), " ")
	for i := 0; i+1 < len(flat); i++ {
		if flat[i] != '.' || flat[i+1] != ' ' {
			continue
		}
		if listMarkerBefore(flat[:i]) {
			continue
		}
		return flat[:i+1]
	}
	return flat
}

// lastWord returns the token ending at the given offset, after the last space.
func lastWord(text string) string {
	if _, after, ok := strings.CutLast(text, " "); ok {
		return after
	}
	return text
}

// isListMarker reports whether word is a numbered or lettered list marker
// without its dot: digits such as "1" or a single letter such as "a".
func isListMarker(word string) bool {
	if word == "" {
		return false
	}
	runes := []rune(word)
	if len(runes) == 1 {
		return unicode.IsLetter(runes[0]) || unicode.IsDigit(runes[0])
	}
	for _, r := range runes {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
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
