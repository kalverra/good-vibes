// Package markdown reads the small subset of Markdown good-vibes relies on:
// ATX headings and the sections they introduce. Headings inside fenced code
// blocks are ignored.
package markdown

import (
	"regexp"
	"strings"
)

// Span is one inline code span: the 1-based line of its opening backticks and
// its text, with a line break inside the span turned into a space.
type Span struct {
	Line int
	Text string
}

var (
	generatedStart = regexp.MustCompile(`^<!--\s*good-vibes:generated\s+\S+\s*-->$`)
	generatedEnd   = regexp.MustCompile(`^<!--\s*good-vibes:end(?:\s+\S+)?\s*-->$`)
)

// ParseHeading reads an ATX heading such as "## TODO" or "### Phase 1: Store".
func ParseHeading(line string) (level int, text string, ok bool) {
	trimmed := strings.TrimSpace(line)
	hashes := 0
	for hashes < len(trimmed) && trimmed[hashes] == '#' {
		hashes++
	}
	if hashes == 0 || hashes > 6 || hashes == len(trimmed) || trimmed[hashes] != ' ' {
		return 0, "", false
	}
	text = strings.TrimSpace(trimmed[hashes+1:])
	if text == "" {
		return 0, "", false
	}
	return hashes, text, true
}

// Title returns the first level-one heading, or an empty string.
func Title(body string) string {
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level, text, ok := ParseHeading(line)
		if ok && level == 1 {
			return text
		}
	}
	return ""
}

// Sections returns level-two headings in document order.
func Sections(body string) []string {
	var sections []string
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		level, text, ok := ParseHeading(line)
		if ok && level == 2 {
			sections = append(sections, text)
		}
	}
	return sections
}

// HasSection reports whether a body has a level-two heading with this text,
// ignoring case and surrounding space.
func HasSection(body, name string) bool {
	for _, section := range Sections(body) {
		if strings.EqualFold(section, name) {
			return true
		}
	}
	return false
}

// Section returns one section including its heading. The section ends at the
// next heading of the same or a higher level, so subsections stay inside it.
func Section(body, name string) (string, bool) {
	lines := strings.Split(body, "\n")
	start, level := findSection(lines, name)
	if start < 0 {
		return "", false
	}
	return strings.TrimSpace(strings.Join(lines[start:sectionEnd(lines, start, level)], "\n")), true
}

// SectionBody returns one section without its heading line.
func SectionBody(body, name string) (string, bool) {
	lines := strings.Split(body, "\n")
	start, level := findSection(lines, name)
	if start < 0 {
		return "", false
	}
	content := lines[start+1 : sectionEnd(lines, start, level)]
	return strings.TrimSpace(strings.Join(content, "\n")), true
}

// HasFence reports whether body holds a fenced code block with this language.
// The language is the first word of the fence's info string, compared without
// case.
func HasFence(body, language string) bool {
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inFence {
			if info, ok := fenceInfo(trimmed); ok {
				if strings.EqualFold(info, language) {
					return true
				}
				inFence = true
			}
			continue
		}
		if isFence(trimmed) {
			inFence = false
		}
	}
	return false
}

// ProseLines counts non-blank lines outside fenced code blocks. Fence lines
// and code inside them do not count.
func ProseLines(body string) int {
	count := 0
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		count++
	}
	return count
}

// WrittenLines counts the lines a person wrote in a body: every line counts,
// blank ones and fence lines included, except the lines inside a
// good-vibes:generated region body. The region's markers still count, because
// they are hand-written. A marker inside a fence is a sample, not a region.
func WrittenLines(body string) int {
	lines := strings.Split(body, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		// A trailing newline ends the last line; it does not start another.
		lines = lines[:len(lines)-1]
	}
	count := 0
	inFence := false
	inGenerated := false
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		switch {
		case inGenerated:
			if generatedEnd.MatchString(trimmed) {
				inGenerated = false
				count++
			}
		case inFence:
			if isFence(trimmed) {
				inFence = false
			}
			count++
		case isFence(trimmed):
			inFence = true
			count++
		case generatedStart.MatchString(trimmed):
			inGenerated = true
			count++
		default:
			count++
		}
	}
	return count
}

// WrittenOutsideGenerated returns, in order, the 1-based line numbers of the
// non-blank lines a person wrote outside a good-vibes:generated region, other
// than the doc's H1. Region markers do not count, because a generated doc has
// to carry them. A generated doc uses this to prove the generator printed
// everything but the title.
func WrittenOutsideGenerated(body string) []int {
	var out []int
	inGenerated := false
	titled := false
	for i, raw := range strings.Split(body, "\n") {
		line := i + 1
		trimmed := strings.TrimSpace(raw)
		switch {
		case inGenerated:
			if generatedEnd.MatchString(trimmed) {
				inGenerated = false
			}
		case generatedStart.MatchString(trimmed):
			inGenerated = true
		case trimmed == "":
		case !titled:
			if level, _, ok := ParseHeading(raw); ok && level == 1 {
				titled = true
				continue
			}
			out = append(out, line)
		default:
			out = append(out, line)
		}
	}
	return out
}

// HasGeneratedRegion reports whether body carries a good-vibes:generated marker
// outside a fence. A marker inside a fence is a sample, not a region.
func HasGeneratedRegion(body string) bool {
	inFence := false
	for raw := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(raw)
		switch {
		case inFence:
			if isFence(trimmed) {
				inFence = false
			}
		case isFence(trimmed):
			inFence = true
		case generatedStart.MatchString(trimmed):
			return true
		}
	}
	return false
}

// CodeSpans returns the inline code spans in a body, in document order. It
// skips fenced code blocks, HTML comments, and good-vibes:generated regions.
// A span may wrap onto the next line of a paragraph; it keeps its first line
// number and the line break becomes a space, as CommonMark specifies. A span
// with no closing run is not a span.
func CodeSpans(body string) []Span {
	var spans []Span
	var (
		inFence     bool
		inComment   bool
		inGenerated bool
		open        bool
		ticks       int
		startLine   int
		text        strings.Builder
	)
	reset := func() {
		open = false
		ticks = 0
		startLine = 0
		text.Reset()
	}
	finish := func() {
		span := strings.Join(strings.Fields(text.String()), " ")
		if span != "" {
			spans = append(spans, Span{Line: startLine, Text: span})
		}
		reset()
	}
	feed := func(line string, number int) {
		for i := 0; i < len(line); {
			if line[i] != '`' {
				if open {
					text.WriteByte(line[i])
				}
				i++
				continue
			}
			run := 0
			for i+run < len(line) && line[i+run] == '`' {
				run++
			}
			switch {
			case !open:
				open = true
				ticks = run
				startLine = number
				text.Reset()
			case run == ticks:
				finish()
			default:
				text.WriteString(line[i : i+run])
			}
			i += run
		}
	}
	for i, raw := range strings.Split(body, "\n") {
		line := i + 1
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
			reset()
			continue
		case isFence(trimmed):
			inFence = true
			reset()
			continue
		case generatedStart.MatchString(trimmed):
			inGenerated = true
			reset()
			continue
		}
		lineText := raw
		if inComment {
			end := strings.Index(lineText, "-->")
			if end < 0 {
				continue
			}
			lineText = lineText[end+3:]
			inComment = false
		}
		for {
			start := strings.Index(lineText, "<!--")
			if start < 0 {
				break
			}
			end := strings.Index(lineText[start+4:], "-->")
			if end < 0 {
				inComment = true
				lineText = lineText[:start]
				break
			}
			lineText = lineText[:start] + lineText[start+4+end+3:]
		}
		if strings.TrimSpace(lineText) == "" {
			reset()
			continue
		}
		if open {
			text.WriteByte(' ')
		}
		feed(lineText, line)
	}
	reset()
	return spans
}

// DropSection removes the first section with this heading, including its
// subsections, up to the next heading of the same or a higher level. It
// reports false and returns the body unchanged when the heading is missing.
func DropSection(body, name string) (string, bool) {
	lines := strings.Split(body, "\n")
	start, level := findSection(lines, name)
	if start < 0 {
		return body, false
	}
	before := strings.TrimRight(strings.Join(lines[:start], "\n"), "\n")
	after := strings.Join(lines[sectionEnd(lines, start, level):], "\n")
	switch {
	case before == "":
		return after, true
	case after == "":
		return before + "\n", true
	default:
		return before + "\n\n" + after, true
	}
}

// ReplaceSection replaces the first section with this heading (including its
// subsections up to the next heading of the same or higher level) with
// newSection. When the heading is missing, newSection is appended.
func ReplaceSection(body, name, newSection string) string {
	lines := strings.Split(body, "\n")
	start, level := findSection(lines, name)
	if start < 0 {
		trimmed := strings.TrimRight(body, "\n")
		if trimmed == "" {
			return newSection + "\n"
		}
		return trimmed + "\n\n" + newSection + "\n"
	}
	end := sectionEnd(lines, start, level)
	before := strings.TrimRight(strings.Join(lines[:start], "\n"), "\n")
	after := strings.TrimLeft(strings.Join(lines[end:], "\n"), "\n")
	switch {
	case before == "" && after == "":
		return newSection + "\n"
	case before == "":
		return newSection + "\n\n" + after
	case after == "":
		return before + "\n\n" + newSection + "\n"
	default:
		return before + "\n\n" + newSection + "\n\n" + after
	}
}

// findSection returns the line index and level of the first heading with this
// text, skipping fenced code.
func findSection(lines []string, name string) (start, level int) {
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		gotLevel, text, ok := ParseHeading(line)
		if ok && strings.EqualFold(text, name) {
			return i, gotLevel
		}
	}
	return -1, 0
}

// sectionEnd returns the index of the heading that closes a section, or the
// line count when the section runs to the end of the document.
func sectionEnd(lines []string, start, level int) int {
	inFence := false
	for i := start + 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if isFence(trimmed) {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if gotLevel, _, ok := ParseHeading(lines[i]); ok && gotLevel <= level {
			return i
		}
	}
	return len(lines)
}

// isFence reports whether a trimmed line opens or closes a code fence.
func isFence(trimmed string) bool {
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

// IsFence reports whether a line opens or closes a fenced code block.
func IsFence(line string) bool {
	return isFence(strings.TrimSpace(line))
}

// fenceInfo returns the first word of a fence's info string. The bool is false
// when the line is not a fence.
func fenceInfo(trimmed string) (string, bool) {
	var rest string
	switch {
	case strings.HasPrefix(trimmed, "```"):
		rest = strings.TrimPrefix(trimmed, "```")
	case strings.HasPrefix(trimmed, "~~~"):
		rest = strings.TrimPrefix(trimmed, "~~~")
	default:
		return "", false
	}
	info, _, _ := strings.Cut(strings.TrimSpace(rest), " ")
	return info, true
}
