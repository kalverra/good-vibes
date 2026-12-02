package markdown

import (
	"strings"
)

// Link is the byte span of one Markdown link destination in a body. Start and
// End delimit the destination text without the surrounding brackets: an inline
// link's parentheses or a reference definition's angle brackets are outside the
// span. A caller reads the destination as body[Start:End].
type Link struct {
	Start int
	End   int
}

// Links returns the destination spans of inline links and reference
// definitions, in document order. Code spans, fenced code blocks, HTML
// comments, and good-vibes:generated regions are skipped, so a sample in a doc
// is not a link. Titles after a destination are left out of the span.
func Links(body string) []Link {
	masked := maskLinks(body)
	var links []Link
	for lineStart := 0; lineStart <= len(body); {
		lineEnd := strings.IndexByte(body[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(body)
		} else {
			lineEnd += lineStart
		}
		line := string(masked[lineStart:lineEnd])
		if at, ok := refDestStart(line); ok {
			if start, end, ok := parseRefDest(line, at); ok && start < end {
				links = append(links, Link{Start: lineStart + start, End: lineStart + end})
			}
		}
		for i := 0; i+1 < len(line); i++ {
			if line[i] != ']' || line[i+1] != '(' {
				continue
			}
			start, end, after, ok := parseInlineDest(line, i+1)
			if !ok {
				continue
			}
			if start < end {
				links = append(links, Link{Start: lineStart + start, End: lineStart + end})
			}
			i = after - 1
		}
		if lineEnd >= len(body) {
			break
		}
		lineStart = lineEnd + 1
	}
	return links
}

// maskLinks returns a copy of body with code spans, fenced code blocks, HTML
// comments, and generated regions replaced by spaces. Byte offsets stay the
// same, so a span found in the mask indexes the original body.
func maskLinks(body string) []byte {
	masked := []byte(body)
	var (
		inFence     bool
		inGenerated bool
		inComment   bool
		spanTicks   int
	)
	for lineStart := 0; lineStart <= len(body); {
		lineEnd := strings.IndexByte(body[lineStart:], '\n')
		if lineEnd < 0 {
			lineEnd = len(body)
		} else {
			lineEnd += lineStart
		}
		line := body[lineStart:lineEnd]
		trimmed := strings.TrimSpace(line)
		switch {
		case inFence:
			blank(masked, lineStart, lineEnd)
			if isFence(trimmed) {
				inFence = false
			}
		case inGenerated:
			blank(masked, lineStart, lineEnd)
			if generatedEnd.MatchString(trimmed) {
				inGenerated = false
			}
		case !inComment && spanTicks == 0 && generatedStart.MatchString(trimmed):
			inGenerated = true
			blank(masked, lineStart, lineEnd)
		case !inComment && spanTicks == 0 && isFence(trimmed):
			inFence = true
			blank(masked, lineStart, lineEnd)
		default:
			maskInline(body, masked, lineStart, lineEnd, &inComment, &spanTicks)
		}
		if lineEnd >= len(body) {
			break
		}
		lineStart = lineEnd + 1
	}
	return masked
}

// maskInline blanks HTML comments and code spans in one line. A comment or span
// that runs past the line leaves its state set for the next line.
func maskInline(body string, masked []byte, lineStart, lineEnd int, inComment *bool, spanTicks *int) {
	i := lineStart
	if *inComment {
		end := strings.Index(body[i:lineEnd], "-->")
		if end < 0 {
			blank(masked, i, lineEnd)
			return
		}
		blank(masked, i, i+end+3)
		i += end + 3
		*inComment = false
	}
	if *spanTicks > 0 {
		at := findTicks(body, i, lineEnd, *spanTicks)
		if at < 0 {
			blank(masked, i, lineEnd)
			return
		}
		blank(masked, i, at+*spanTicks)
		i = at + *spanTicks
		*spanTicks = 0
	}
	for i < lineEnd {
		if strings.HasPrefix(body[i:lineEnd], "<!--") {
			end := strings.Index(body[i+4:lineEnd], "-->")
			if end < 0 {
				blank(masked, i, lineEnd)
				*inComment = true
				return
			}
			blank(masked, i, i+4+end+3)
			i += 4 + end + 3
			continue
		}
		if body[i] != '`' {
			i++
			continue
		}
		run := 0
		for i+run < lineEnd && body[i+run] == '`' {
			run++
		}
		if at := findTicks(body, i+run, lineEnd, run); at >= 0 {
			blank(masked, i, at+run)
			i = at + run
			continue
		}
		// The span runs onto a later line, or has no closer. Leave the
		// backticks alone in the second case, as CommonMark does.
		*spanTicks = run
		blank(masked, i, lineEnd)
		return
	}
}

// findTicks returns the index of a run of exactly ticks backticks in
// body[from:to], or -1.
func findTicks(body string, from, to, ticks int) int {
	for i := from; i < to; {
		if body[i] != '`' {
			i++
			continue
		}
		end := i
		for end < to && body[end] == '`' {
			end++
		}
		if end-i == ticks {
			return i
		}
		i = end
	}
	return -1
}

// blank replaces a byte range with spaces, preserving its length.
func blank(masked []byte, start, end int) {
	for i := start; i < end && i < len(masked); i++ {
		masked[i] = ' '
	}
}

// refDestStart returns the offset where a reference definition's destination
// starts, for a line such as "[label]: path.md". It reports false for any other
// line.
func refDestStart(line string) (int, bool) {
	i := 0
	for i < len(line) && line[i] == ' ' && i < 3 {
		i++
	}
	if i >= len(line) || line[i] != '[' {
		return 0, false
	}
	closeAt := strings.IndexByte(line[i:], ']')
	if closeAt < 1 {
		return 0, false
	}
	closeAt += i
	if closeAt+1 >= len(line) || line[closeAt+1] != ':' {
		return 0, false
	}
	at := closeAt + 2
	for at < len(line) && (line[at] == ' ' || line[at] == '\t') {
		at++
	}
	return at, at < len(line)
}

// parseRefDest parses a reference definition destination starting at at. It
// returns the span of the destination text and skips an optional title.
func parseRefDest(line string, at int) (start, end int, ok bool) {
	if at >= len(line) {
		return 0, 0, false
	}
	if line[at] == '<' {
		closeAt := strings.IndexByte(line[at+1:], '>')
		if closeAt < 0 {
			return 0, 0, false
		}
		return at + 1, at + 1 + closeAt, true
	}
	end = at
	for end < len(line) && line[end] != ' ' && line[end] != '\t' {
		if line[end] == '\\' && end+1 < len(line) {
			end += 2
			continue
		}
		end++
	}
	return at, end, true
}

// parseInlineDest parses the destination after an inline link's opening
// parenthesis at open. It returns the destination span and the index just past
// the closing parenthesis.
func parseInlineDest(line string, open int) (start, end, after int, ok bool) {
	i := open + 1
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return 0, 0, 0, false
	}
	if line[i] == '<' {
		closeAt := strings.IndexByte(line[i+1:], '>')
		if closeAt < 0 {
			return 0, 0, 0, false
		}
		start, end = i+1, i+1+closeAt
		i = end + 1
	} else {
		start = i
		depth := 0
		for i < len(line) {
			switch line[i] {
			case '\\':
				if i+1 < len(line) {
					i += 2
					continue
				}
			case '(':
				depth++
			case ')':
				if depth == 0 {
					goto destDone
				}
				depth--
			case ' ', '\t':
				goto destDone
			}
			i++
		}
	destDone:
		end = i
	}
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) {
		return 0, 0, 0, false
	}
	if line[i] == ')' {
		return start, end, i + 1, true
	}
	if line[i] != '"' && line[i] != '\'' && line[i] != '(' {
		return 0, 0, 0, false
	}
	closer := line[i]
	if closer == '(' {
		closer = ')'
	}
	closeAt := strings.IndexByte(line[i+1:], closer)
	if closeAt < 0 {
		return 0, 0, 0, false
	}
	i += 1 + closeAt + 1
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || line[i] != ')' {
		return 0, 0, 0, false
	}
	return start, end, i + 1, true
}
