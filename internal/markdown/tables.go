package markdown

import "strings"

// Table is one pipe table outside fenced code blocks, HTML comments, and
// good-vibes:generated regions. Line is the 1-based line of its header row.
type Table struct {
	// Line is the line of the header row.
	Line int
	// First holds the trimmed first cell of each body row. The header and the
	// delimiter row are not part of it.
	First []string
}

// Tables returns every pipe table in body, in document order. A table needs a
// header row and a delimiter row under it, as GitHub renders one. It ends at
// the first blank line or line without a pipe. A table inside a fence, an HTML
// comment, or a generated region is an example or generated output, not a
// hand-written table.
func Tables(body string) []Table {
	lines := strings.Split(body, "\n")
	// texts holds each line with comments removed; keep is false for a line
	// that is code, generated output, or inside a comment.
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
	var tables []Table
	for i := 0; i+1 < len(lines); i++ {
		if !keep[i] || !keep[i+1] || !strings.Contains(texts[i], "|") || !isDelimiterRow(texts[i+1]) {
			continue
		}
		table := Table{Line: i + 1}
		j := i + 2
		for ; j < len(lines); j++ {
			if !keep[j] || !strings.Contains(texts[j], "|") {
				break
			}
			table.First = append(table.First, firstCell(texts[j]))
		}
		tables = append(tables, table)
		i = j - 1
	}
	return tables
}

// isDelimiterRow reports whether a line is a table's delimiter row: cells of
// dashes with optional alignment colons, separated by pipes.
func isDelimiterRow(line string) bool {
	if !strings.Contains(line, "|") {
		return false
	}
	cells := splitRow(line)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		cell = strings.TrimPrefix(strings.TrimSuffix(strings.TrimSpace(cell), ":"), ":")
		if cell == "" || strings.Trim(cell, "-") != "" {
			return false
		}
	}
	return true
}

// firstCell returns the trimmed text before a row's first pipe.
func firstCell(line string) string {
	cells := splitRow(line)
	return cells[0]
}

// splitRow splits one table row into trimmed cells. A pipe escaped with a
// backslash is content, and an outer pipe is a border.
func splitRow(line string) []string {
	line = strings.TrimPrefix(strings.TrimSpace(line), "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = line[:len(line)-1]
	}
	var (
		cells   []string
		cell    strings.Builder
		escaped bool
	)
	for i := range len(line) {
		char := line[i]
		switch {
		case escaped:
			cell.WriteByte(char)
			escaped = false
		case char == '\\':
			cell.WriteByte(char)
			escaped = true
		case char == '|':
			cells = append(cells, strings.TrimSpace(cell.String()))
			cell.Reset()
		default:
			cell.WriteByte(char)
		}
	}
	cells = append(cells, strings.TrimSpace(cell.String()))
	return cells
}
