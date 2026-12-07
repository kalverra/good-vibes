// Package review owns the standards a reviewer applies: the built-in coding
// standards plus the files a person configures.
package review

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/kalverra/good-vibes/internal/frontmatter"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/templates"
)

// Reserved review_context entries. Default names the built-in standards, and
// Inherit splices in the list the layer below resolved.
const (
	Default = "@default"
	Inherit = "@inherit"
)

// ReviewFileName is the repo standards file that applies to its folder and every
// folder below it.
const ReviewFileName = "REVIEW.md"

// ReviewFileLineLimit is the line count above which Load warns that a REVIEW.md
// file is long. The file still applies.
const ReviewFileLineLimit = 200

// Source is one layer of the review standards stack and where it came from.
type Source struct {
	// Label names the source in a prompt or report. A configured file keeps
	// the entry the person wrote.
	Label string
	// Origin names where the source came from, such as "embedded", a config
	// layer, or the base revision a REVIEW.md file was read at.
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
	// Warnings names REVIEW.md files over ReviewFileLineLimit. They still
	// apply.
	Warnings []string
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

// Load resolves each configured entry into the standards stack, then reads the
// repo's REVIEW.md files at rev. Default names the built-in standards, a
// relative path resolves from the project root, and ~/ means the home folder.
// YAML front matter is dropped and an empty body is skipped, so a skill file
// contributes its text only. A nil repo or an empty rev leaves the repo files
// out.
func Load(projectDir string, entries, origins []string, repo *gitx.Repo, rev string) (Stack, error) {
	stack := Stack{Standards: make([]Source, 0, len(entries))}
	for i, raw := range entries {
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
				Origin: entryOrigin(origins, i),
				Body:   body,
			})
		}
	}
	return stack.AtRev(repo, rev)
}

// AtRev returns the stack with Root, Nested, and Warnings read from repo at
// rev, keeping the standards already loaded. A mid-run reload uses it so an
// edited or deleted standards file never changes a run after start. A nil repo
// or an empty rev leaves the repo files out.
func (s Stack) AtRev(repo *gitx.Repo, rev string) (Stack, error) {
	s.Root = nil
	s.Nested = nil
	s.Warnings = nil
	if repo == nil || strings.TrimSpace(rev) == "" {
		return s, nil
	}
	if err := loadRepoFiles(&s, repo, rev); err != nil {
		return Stack{}, err
	}
	return s, nil
}

// entryOrigin returns the layer that named one configured entry, or "config"
// when the caller supplied no per-entry origins.
func entryOrigin(origins []string, index int) string {
	if index < len(origins) {
		if origin := strings.TrimSpace(origins[index]); origin != "" {
			return origin
		}
	}
	return "config"
}

// loadRepoFiles reads REVIEW.md at the root and every nested one at rev. The
// root goes to Root; the rest sort by folder depth then path. A long file adds a
// warning and still applies.
func loadRepoFiles(stack *Stack, repo *gitx.Repo, rev string) error {
	files := repo.FilesAt(rev)
	paths, err := files.List("")
	if err != nil {
		return fmt.Errorf("list %s files at %s: %w", ReviewFileName, rev, err)
	}
	for _, name := range paths {
		base := path.Base(name)
		if base != ReviewFileName {
			continue
		}
		content, ok, err := files.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read %s at %s: %w", name, rev, err)
		}
		if !ok {
			continue
		}
		body := strings.TrimSpace(string(content))
		if body == "" {
			continue
		}
		source := Source{
			Label:  filepath.ToSlash(name),
			Origin: rev,
			Body:   body,
		}
		if filepath.ToSlash(name) == ReviewFileName {
			stack.Root = &source
		} else {
			stack.Nested = append(stack.Nested, source)
		}
		if lines := LineCount(body); lines > ReviewFileLineLimit {
			stack.Warnings = append(stack.Warnings, fmt.Sprintf(
				"%s has %d lines; reviewers still apply it (over %d)",
				source.Label, lines, ReviewFileLineLimit,
			))
		}
	}
	slices.SortFunc(stack.Nested, func(a, b Source) int {
		if depth := pathDepth(a.Label) - pathDepth(b.Label); depth != 0 {
			return depth
		}
		return strings.Compare(a.Label, b.Label)
	})
	return nil
}

// LineCount counts the lines in a non-empty, trimmed body. It reports how much
// text a source adds, so `good-vibes standards` and the long-file warning agree.
func LineCount(body string) int {
	if strings.TrimSpace(body) == "" {
		return 0
	}
	return strings.Count(strings.TrimSpace(body), "\n") + 1
}

// pathDepth is how many folders a repo path sits under the root.
func pathDepth(name string) int {
	return strings.Count(filepath.ToSlash(name), "/")
}

// Scoped returns the nested REVIEW.md files whose folder holds one of paths.
// The root file stays out: Stable already carries it. A source keeps the order
// it loaded in, root to deepest.
func (s Stack) Scoped(paths []string) []Source {
	if len(s.Nested) == 0 || len(paths) == 0 {
		return nil
	}
	scoped := make([]Source, 0, len(s.Nested))
	for _, source := range s.Nested {
		dir := path.Dir(filepath.ToSlash(source.Label))
		for _, changed := range paths {
			changed = filepath.ToSlash(changed)
			if changed == dir || strings.HasPrefix(changed, dir+"/") {
				scoped = append(scoped, source)
				break
			}
		}
	}
	return scoped
}

// RulesBlock renders sources as one Markdown block, each headed by its repo
// path, so a reviewer can tell which file a rule comes from.
func RulesBlock(sources []Source) string {
	var b strings.Builder
	for i, source := range sources {
		if i > 0 {
			b.WriteString("\n\n")
		}
		fmt.Fprintf(&b, "### %s\n\n%s", source.Label, strings.TrimSpace(source.Body))
	}
	return b.String()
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
