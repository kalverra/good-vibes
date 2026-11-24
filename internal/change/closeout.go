package change

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/kalverra/good-vibes/internal/markdown"
)

// CloseoutFile is the close-out an agent writes before a change closes.
const CloseoutFile = "closeout.md"

// CloseoutGuide is the close-out contract. The close skill and the run's
// close-out prompt both carry it, so the rules live in one place.
//
//go:embed closeout_guide.md
var CloseoutGuide string

// CloseoutSections are the sections every close-out must have, in order.
// `done` appends them to the ADR after the proposal's sections.
var CloseoutSections = []string{
	SectionOverview,
	SectionConsequences,
	SectionAlternatives,
	SectionImplementationNotes,
	SectionFollowUps,
}

// htmlComment matches template hints, which do not count as content.
var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

// Closeout is a parsed closeout.md.
type Closeout struct {
	Path string
	Body string
}

// CloseoutPath is the close-out file for this change.
func (c *Change) CloseoutPath() string {
	return filepath.Join(c.Dir, CloseoutFile)
}

// LoadCloseout reads the close-out for this change. A missing file wraps
// fs.ErrNotExist.
func (c *Change) LoadCloseout() (*Closeout, error) {
	path := c.CloseoutPath()
	content, err := os.ReadFile(path) //nolint:gosec // path comes from the change folder, not untrusted input
	if err != nil {
		return nil, fmt.Errorf("read close-out: %w", err)
	}
	return &Closeout{Path: path, Body: string(content)}, nil
}

// Sections returns the body of each required section, in order. A missing or
// empty section is an error that names every problem at once.
func (c *Closeout) Sections() ([]string, error) {
	bodies := make([]string, 0, len(CloseoutSections))
	var problems []string
	for _, name := range CloseoutSections {
		body, ok := markdown.SectionBody(c.Body, name)
		body = strings.TrimSpace(htmlComment.ReplaceAllString(body, ""))
		switch {
		case !ok:
			problems = append(problems, fmt.Sprintf(`missing "## %s"`, name))
		case name == SectionOverview && body == "":
			problems = append(
				problems,
				`"## Overview" is empty; include a mermaid diagram visualizing the overall changes`,
			)
		case body == "":
			problems = append(problems, fmt.Sprintf(`"## %s" is empty; write "None." if nothing applies`, name))
		case name == SectionOverview && !markdown.HasFence(body, "mermaid"):
			problems = append(problems, `"## Overview" must include a mermaid diagram visualizing the overall changes`)
		}
		bodies = append(bodies, body)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %s", c.Path, strings.Join(problems, "; "))
	}
	return bodies, nil
}

// closeoutSections loads and validates the close-out. Without one, skipMissing
// returns no sections and anything else is an error that names the skill. A
// close-out that exists is always validated: --force skips a missing file, not
// an incomplete one.
func closeoutSections(c *Change, skipMissing bool) ([]string, error) {
	closeout, err := c.LoadCloseout()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if skipMissing {
				return nil, nil
			}
			return nil, fmt.Errorf(
				"change %q has no %s; write it with the close skill or pass --force",
				c.Slug,
				CloseoutFile,
			)
		}
		return nil, err
	}
	return closeout.Sections()
}
