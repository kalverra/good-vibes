package change

import (
	"fmt"
	"os"
	"strings"
)

// Design is a parsed design.md.
type Design struct {
	Path string
	Body string
}

// LoadDesign reads the design for this change.
func (c *Change) LoadDesign() (*Design, error) {
	return LoadDesign(c.DesignPath())
}

// LoadDesign reads a design file.
func LoadDesign(path string) (*Design, error) {
	content, err := os.ReadFile(path) //nolint:gosec // path comes from the change folder, not untrusted input
	if err != nil {
		return nil, fmt.Errorf("read design: %w", err)
	}
	return &Design{Path: path, Body: string(content)}, nil
}

// Todo parses the task list section of a design.
func (d *Design) Todo() (*Todo, error) {
	return ParseTodo(d.Body)
}

// Title returns the first level-one heading, or an empty string.
func Title(body string) string {
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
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

// Sections returns level-two headings in document order. Headings inside
// fenced code blocks are ignored.
func Sections(body string) []string {
	var sections []string
	inFence := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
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
