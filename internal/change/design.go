package change

import (
	"fmt"
	"os"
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
