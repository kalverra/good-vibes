package markdown

import "strings"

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
