// Package review owns the standards a reviewer applies: the built-in coding
// standards plus the files a person configures.
package review

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/templates"
)

// Reserved review_context entries. Default names the built-in standards, and
// Inherit splices in the list the layer below resolved.
const (
	Default = "@default"
	Inherit = "@inherit"
)

// Source is one layer of the review standards stack and where it came from.
type Source struct {
	// Label names the source in a prompt or report. A configured file keeps
	// the entry the person wrote.
	Label string
	// Origin names where the source came from, such as "embedded" or "config".
	Origin string
	// Body is the source text, trimmed, with front matter dropped.
	Body string
}

// Stack is the resolved standards for one run: the configured layers in order,
// then the root REVIEW.md and any nested ones.
type Stack struct {
	// Standards are the built-in and configured sources, in order.
	Standards []Source
	// Root is REVIEW.md at the repo root, if the run has one.
	Root *Source
	// Nested are every other REVIEW.md, sorted by folder depth then path.
	Nested []Source
}

// Builtin returns the embedded standards body. The embed is fixed at build
// time, so a read failure is a build bug.
func Builtin() string {
	content, err := templates.File(templates.TemplateReviewStandards)
	if err != nil {
		panic(fmt.Sprintf("read built-in review standards: %v", err))
	}
	return strings.TrimSpace(string(content))
}

// Load resolves each configured entry into the standards stack. Default names
// the built-in standards, a relative path resolves from the project root, and
// ~/ means the home folder. YAML front matter is dropped and an empty body is
// skipped, so a skill file contributes its text only.
func Load(projectDir string, entries []string) (Stack, error) {
	stack := Stack{Standards: make([]Source, 0, len(entries))}
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		switch {
		case entry == "":
			continue
		case entry == Default:
			stack.Standards = append(stack.Standards, Source{
				Label:  "built-in standards",
				Origin: "embedded",
				Body:   Builtin(),
			})
		case strings.HasPrefix(entry, "@"):
			return Stack{}, fmt.Errorf("unknown review_context entry %q", entry)
		default:
			body, err := readBody(projectDir, entry)
			if err != nil {
				return Stack{}, err
			}
			if body == "" {
				continue
			}
			stack.Standards = append(stack.Standards, Source{
				Label:  entry,
				Origin: "config",
				Body:   body,
			})
		}
	}
	return stack, nil
}

// Stable returns the standards that stay the same for a whole run: the
// configured layers and the root REVIEW.md, joined as one block.
func (s Stack) Stable() string {
	parts := make([]string, 0, len(s.Standards)+1)
	for _, source := range s.Standards {
		if body := strings.TrimSpace(source.Body); body != "" {
			parts = append(parts, body)
		}
	}
	if s.Root != nil {
		if body := strings.TrimSpace(s.Root.Body); body != "" {
			parts = append(parts, body)
		}
	}
	return strings.Join(parts, "\n\n")
}

// readBody reads one configured standards file and returns its trimmed body
// with front matter dropped.
func readBody(projectDir, entry string) (string, error) {
	path, err := ResolvePath(projectDir, entry)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(path) //nolint:gosec // the person names the context file
	if err != nil {
		return "", fmt.Errorf("read review context %q (%s): %w", entry, path, err)
	}
	if _, body, ok := frontmatter.Split(content); ok {
		content = body
	}
	return strings.TrimSpace(string(content)), nil
}

// ResolvePath turns a configured standards or prompt path into a filesystem
// path. A leading "~/" means the user's home folder; any other relative path
// resolves against the project root.
func ResolvePath(projectDir, raw string) (string, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return "", errors.New("path is empty")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("find home folder for %s: %w", raw, err)
		}
		if path == "~" {
			return home, nil
		}
		return filepath.Join(home, path[2:]), nil
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	return filepath.Join(projectDir, path), nil
}
