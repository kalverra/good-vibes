package markdown

import (
	"regexp"
	"strings"
)

// Fence is one fenced code block. Its line numbers are 1-based lines in the
// body passed to Fences.
type Fence struct {
	// Line is the line of the opening fence.
	Line int
	// Lang is the first word of the info string, lower case. It is empty for a
	// bare fence.
	Lang string
	// Info is the whole info string, trimmed.
	Info string
	// Body holds the lines between the fences, with the opening fence's indent
	// removed.
	Body string
	// Generated reports whether the fence sits inside a good-vibes:generated
	// region.
	Generated bool
	// Marker is the unchecked marker on the nearest non-blank line above the
	// fence, or nil.
	Marker *UncheckedMarker
}

// UncheckedMarker is a good-vibes:unchecked comment that opts a fence out of
// its language's check. Line is the comment's 1-based line in the body.
type UncheckedMarker struct {
	Line   int
	Reason string
}

// uncheckedMarker recognizes the opt-out comment. The reason is optional here
// so the marker rule can report a missing one.
var uncheckedMarker = regexp.MustCompile(`^<!--\s*good-vibes:unchecked(?:\s+(.*?))?\s*-->$`)

// Fences returns every fenced code block in body in document order, along with
// every good-vibes:unchecked marker that has no fence below it. A closing fence
// uses the opening character, is at least as long, and has no info string, as
// in CommonMark. An unclosed fence runs to the end of the body. A line indented
// by a tab or more than three spaces is indented code, so a fence nested deep in
// a list is not a fence. A fence in a good-vibes:generated region is returned
// with Generated set, so the caller decides whether to check it. Fences holds no
// policy about languages, doc types, or config.
func Fences(body string) (fences []Fence, stray []UncheckedMarker) {
	lines := strings.Split(body, "\n")
	var (
		inFence     bool
		inGenerated bool
		pending     *UncheckedMarker
		open        Fence
		fenceChar   byte
		fenceLen    int
		indent      int
		content     []string
	)
	flushStray := func() {
		if pending != nil {
			stray = append(stray, *pending)
			pending = nil
		}
	}
	closeFence := func() {
		open.Body = strings.Join(content, "\n")
		fences = append(fences, open)
		content = nil
		inFence = false
	}
	for i, raw := range lines {
		line := i + 1
		trimmed := strings.TrimSpace(raw)
		if inFence {
			if char, length, rest, ok := FenceLine(raw); ok && char == fenceChar && length >= fenceLen && rest == "" {
				closeFence()
				continue
			}
			content = append(content, trimFenceIndent(raw, indent))
			continue
		}
		if !inGenerated && generatedStart.MatchString(trimmed) {
			inGenerated = true
			flushStray()
			continue
		}
		if inGenerated {
			if generatedEnd.MatchString(trimmed) {
				inGenerated = false
			}
			// A fence in a region is generated output, but it is still a fence.
			// A marker comment inside the region is output too, not a comment
			// about this doc.
			if char, length, rest, ok := FenceLine(raw); ok {
				inFence = true
				fenceChar, fenceLen, indent = char, length, leadingSpaces(raw)
				open = Fence{Line: line, Lang: fenceLang(rest), Info: rest, Generated: true}
			}
			continue
		}
		if char, length, rest, ok := FenceLine(raw); ok {
			inFence = true
			fenceChar, fenceLen, indent = char, length, leadingSpaces(raw)
			open = Fence{Line: line, Lang: fenceLang(rest), Info: rest, Marker: pending}
			pending = nil
			continue
		}
		if match := uncheckedMarker.FindStringSubmatch(trimmed); match != nil && !isIndentedCode(raw) {
			flushStray()
			pending = &UncheckedMarker{Line: line, Reason: strings.TrimSpace(match[1])}
			continue
		}
		if trimmed != "" {
			flushStray()
		}
	}
	if inFence {
		closeFence()
	}
	flushStray()
	return fences, stray
}

// FenceLine recognizes a code fence. The character and length identify the
// fence, and rest is the info string on an opening fence or empty on a closing
// one. Up to three leading spaces are allowed, as in CommonMark.
func FenceLine(line string) (char byte, length int, rest string, ok bool) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" {
		return 0, 0, "", false
	}
	char = trimmed[0]
	if char != '`' && char != '~' {
		return 0, 0, "", false
	}
	for length < len(trimmed) && trimmed[length] == char {
		length++
	}
	if length < 3 {
		return 0, 0, "", false
	}
	return char, length, strings.TrimSpace(trimmed[length:]), true
}

// fenceLang returns the first word of an info string, lower case.
func fenceLang(info string) string {
	fields := strings.Fields(info)
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

// leadingSpaces counts a line's leading spaces. A fence line has at most three.
func leadingSpaces(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

// isIndentedCode reports whether a line is an indented code block: a tab or
// more than three spaces before its first character.
func isIndentedCode(line string) bool {
	return strings.HasPrefix(line, "\t") || leadingSpaces(line) > 3
}

// trimFenceIndent removes up to n leading spaces, so a fence inside a list
// keeps its sample flush with the fence's own column.
func trimFenceIndent(line string, n int) string {
	i := 0
	for i < n && i < len(line) && line[i] == ' ' {
		i++
	}
	return line[i:]
}
