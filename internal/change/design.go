package change

import (
	"fmt"
	"os"

	"github.com/kalverra/good-vibes/internal/markdown"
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

// Reviews parses the review checklist section of a design.
func (d *Design) Reviews() (*Reviews, error) {
	return ParseReviews(d.Body)
}

// TrimDesign drops the TODO and Reviews sections from a design body for an
// agent prompt. The prompt carries the current task and its phase, so the full
// plan would only show later tasks the agent must not start.
func TrimDesign(body string) string {
	trimmed, _ := markdown.DropSection(body, "TODO")
	trimmed, _ = markdown.DropSection(trimmed, "Reviews")
	return trimmed
}
