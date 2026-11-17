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

	"gopkg.in/yaml.v3"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// CloseoutFile is the close-out an agent writes before a change closes.
const CloseoutFile = "closeout.md"

// CloseoutDraftKey is the front matter key that marks a close-out a person has
// not reviewed yet.
const CloseoutDraftKey = "draft"

// CloseoutGuide is the close-out contract. The close skill and the run's draft
// prompt both carry it, so the rules live in one place.
//
//go:embed closeout_guide.md
var CloseoutGuide string

// CloseoutSections are the sections every close-out must have, in order.
// `done` appends them to the ADR after the proposal's sections.
var CloseoutSections = []string{"Consequences", "Alternatives considered", "Implementation notes", "Follow-ups"}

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

// IsDraft reports whether the close-out still carries the `draft: true`
// marker a run writes.
func (c *Closeout) IsDraft() bool {
	return CloseoutIsDraft([]byte(c.Body))
}

// CloseoutIsDraft reports whether a close-out body still carries the
// `draft: true` marker. A close-out without front matter, or with any other
// draft value, is not a draft.
func CloseoutIsDraft(content []byte) bool {
	header, _, ok := frontmatter.Split(content)
	if !ok {
		return false
	}
	var meta struct {
		Draft bool `yaml:"draft"`
	}
	if err := yaml.Unmarshal(header, &meta); err != nil {
		return false
	}
	return meta.Draft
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
		case body == "":
			problems = append(problems, fmt.Sprintf(`"## %s" is empty; write "None." if nothing applies`, name))
		}
		bodies = append(bodies, body)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %s", c.Path, strings.Join(problems, "; "))
	}
	return bodies, nil
}

// closeoutDraftProblem refuses a close-out a run drafted and nobody has
// reviewed. Deleting the marker line is the person's record of reading it.
// Force skips the check, and a missing close-out is left to closeoutSections.
func closeoutDraftProblem(c *Change, force bool) error {
	if force {
		return nil
	}
	closeout, err := c.LoadCloseout()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	if !closeout.IsDraft() {
		return nil
	}
	return errors.New(
		`closeout.md is still a draft: read it, delete "draft: true", then close, or pass --force`,
	)
}

// closeoutSections loads and validates the close-out. Without one, force
// returns no sections and anything else is an error that names the skill.
func closeoutSections(c *Change, force bool) ([]string, error) {
	closeout, err := c.LoadCloseout()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if force {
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
