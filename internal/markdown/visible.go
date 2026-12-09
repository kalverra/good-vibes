package markdown

import "strings"

// ProseSection is the visible prose under one heading, up to the next heading
// of any level. Heading lines, fences, HTML comments, generated regions, and
// indented code do not count.
type ProseSection struct {
	Heading string // "" for text before the first heading
	Lines   int    // non-blank visible lines
	Words   int    // strings.Fields over the visible text
}

// ProseSections splits a body into visible prose sections at every heading,
// any level. A leading section with an empty heading carries the text before
// the first heading, and is dropped when that text is empty.
func ProseSections(body string) []ProseSection {
	texts, keep := visibleLines(body)
	var sections []ProseSection
	var current ProseSection
	flush := func() {
		if current.Heading == "" && current.Lines == 0 && current.Words == 0 {
			return
		}
		sections = append(sections, current)
	}
	for i, text := range texts {
		if !keep[i] {
			continue
		}
		if _, heading, ok := ParseHeading(text); ok {
			flush()
			current = ProseSection{Heading: heading}
			continue
		}
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			continue
		}
		current.Lines++
		current.Words += len(strings.Fields(trimmed))
	}
	flush()
	return sections
}

// VisibleText returns the hand-written prose in body: HTML comments are
// removed, and fenced code, generated regions, and indented code are dropped.
// Visible lines are joined with a newline. Inline code spans stay, because a
// name in a code span is still a name a reader meets in the doc.
func VisibleText(body string) string {
	texts, keep := visibleLines(body)
	var text strings.Builder
	for i, line := range texts {
		if !keep[i] {
			continue
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(line)
	}
	return text.String()
}

// visibleLines returns each line of body with HTML comments removed, and a
// keep flag that is false for a line that is code, generated output, or inside
// a comment. Fences, generated regions, and indented code are examples, not
// hand-written prose. A comment that starts on one line and ends on a later
// one keeps the text after its end.
func visibleLines(body string) ([]string, []bool) {
	lines := strings.Split(body, "\n")
	texts := make([]string, len(lines))
	keep := make([]bool, len(lines))
	var (
		inFence     bool
		inComment   bool
		inGenerated bool
	)
	for i, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		switch {
		case inGenerated:
			if generatedEnd.MatchString(trimmed) {
				inGenerated = false
			}
			continue
		case inFence:
			if isFence(trimmed) {
				inFence = false
			}
			continue
		case isFence(trimmed):
			inFence = true
			continue
		case generatedStart.MatchString(trimmed):
			inGenerated = true
			continue
		}
		text := raw
		if inComment {
			end := strings.Index(text, "-->")
			if end < 0 {
				continue
			}
			text = text[end+3:]
			inComment = false
		}
		for {
			start := strings.Index(text, "<!--")
			if start < 0 {
				break
			}
			end := strings.Index(text[start+4:], "-->")
			if end < 0 {
				inComment = true
				text = text[:start]
				break
			}
			text = text[:start] + text[start+4+end+3:]
		}
		if isIndentedCode(raw) {
			continue
		}
		texts[i] = text
		keep[i] = true
	}
	return texts, keep
}
