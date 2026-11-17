package docs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/config"
)

// lintCovers checks the covers entries on one doc. A covers entry is a plain
// project-relative path, either a file or a directory. The rule reports an
// empty entry, a glob, an absolute path, a path that leaves the project, a
// duplicate, an entry that does not exist, and covers on a decision doc.
func lintCovers(
	doc *Doc,
	cfg config.DocsConfig,
	opts LintOptions,
	projectDir string,
	add func(rule, message string),
	addAt func(rule, message string, severity Severity),
) {
	if len(doc.Meta.Covers) == 0 {
		return
	}
	if doc.Meta.Type == "decision" {
		add("covers", "a decision doc is history; it does not cover code")
		return
	}
	seen := make(map[string]bool, len(doc.Meta.Covers))
	for _, raw := range doc.Meta.Covers {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			add("covers", "empty entry: name a project-relative path")
			continue
		}
		if problem := coversProblem(entry); problem != "" {
			add("covers", fmt.Sprintf("%q: %s", entry, problem))
			continue
		}
		clean := path.Clean(entry)
		if seen[clean] {
			add("covers", fmt.Sprintf("%q is listed twice", clean))
			continue
		}
		seen[clean] = true
		if _, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(clean))); err == nil {
			continue
		}
		// A path this change deleted must be dropped from the doc that covers
		// it now, even though the diff did not edit the doc. Drift from before
		// the change keeps the existing level, like every other rule.
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if changedUnder(opts.Changed, clean) {
			severity = changedSeverity(cfg.Lint)
		}
		addAt("covers", fmt.Sprintf("%q does not exist", clean), severity)
	}
}

// coversProblem returns why an entry is not a plain project-relative path, or
// an empty string when it is one.
func coversProblem(entry string) string {
	switch {
	case strings.ContainsAny(entry, "*?[{"):
		return "covers entries are plain paths, not globs"
	case strings.HasPrefix(entry, "/"):
		return "covers entries are project-relative, not absolute"
	}
	clean := path.Clean(entry)
	if escapesRoot(clean) {
		return "covers entry leaves the project"
	}
	if clean == "." {
		return "covers entry must name a path under the project root"
	}
	return ""
}

// changedUnder reports whether changed holds a path that covers touches: the
// entry itself or any path under it.
func changedUnder(changed map[string]bool, entry string) bool {
	if len(changed) == 0 {
		return false
	}
	prefix := entry + "/"
	for rel := range changed {
		if rel == entry || strings.HasPrefix(rel, prefix) {
			return true
		}
	}
	return false
}
