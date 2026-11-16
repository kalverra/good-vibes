// Package markdown reads the small subset of Markdown good-vibes relies on:
// ATX headings and the sections they introduce. Headings inside fenced code
// blocks are ignored.
package markdown

import "strings"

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
