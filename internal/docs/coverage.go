package docs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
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

// ImpactDoc is one doc whose coverage a diff touched and that the diff did not
// edit.
type ImpactDoc struct {
	// Rel is the project-relative doc path.
	Rel string
	// Entries are the covers entries the diff hit, in front matter order.
	Entries []string
	// Changed are the changed paths under those entries, sorted.
	Changed []string
}

// Impact returns the docs to re-check for a set of changed paths, sorted by
// Rel. A doc is on the list when a changed path equals one of its covers
// entries or sits under one, and the diff did not edit the doc itself. Decision
// docs are history and never appear. The function is pure: the same scan and
// paths give the same list.
func (s Scan) Impact(changed []string) []ImpactDoc {
	changedSet, paths := normalizePaths(changed)
	if len(paths) == 0 {
		return nil
	}
	var impact []ImpactDoc
	for _, doc := range s.Docs {
		if doc.Meta.Type == "decision" || changedSet[doc.Rel] {
			continue
		}
		entries, hits := coveredBy(doc.Meta.Covers, paths)
		if len(entries) == 0 {
			continue
		}
		hitPaths := make([]string, 0, len(hits))
		for rel := range hits {
			hitPaths = append(hitPaths, rel)
		}
		sort.Strings(hitPaths)
		impact = append(impact, ImpactDoc{Rel: doc.Rel, Entries: entries, Changed: hitPaths})
	}
	sort.Slice(impact, func(i, j int) bool { return impact[i].Rel < impact[j].Rel })
	return impact
}

// normalizePaths cleans changed paths and returns them as a set plus a sorted
// unique list.
func normalizePaths(changed []string) (map[string]bool, []string) {
	set := make(map[string]bool, len(changed))
	for _, raw := range changed {
		clean := path.Clean(strings.TrimSpace(raw))
		if clean == "" || clean == "." {
			continue
		}
		set[clean] = true
	}
	paths := make([]string, 0, len(set))
	for rel := range set {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return set, paths
}

// coveredBy returns the cleaned covers entries that hit paths, in front matter
// order, and every path they hit.
func coveredBy(covers, paths []string) ([]string, map[string]bool) {
	seen := make(map[string]bool, len(covers))
	var entries []string
	hits := map[string]bool{}
	for _, raw := range covers {
		entry := path.Clean(strings.TrimSpace(raw))
		if entry == "" || entry == "." || seen[entry] {
			continue
		}
		seen[entry] = true
		var matched []string
		for _, rel := range paths {
			if pathUnder(rel, entry) {
				matched = append(matched, rel)
			}
		}
		if len(matched) == 0 {
			continue
		}
		entries = append(entries, entry)
		for _, rel := range matched {
			hits[rel] = true
		}
	}
	return entries, hits
}

// pathUnder reports whether rel is entry itself or sits under it.
func pathUnder(rel, entry string) bool {
	return rel == entry || strings.HasPrefix(rel, entry+"/")
}

// changedUnder reports whether changed holds a path that covers touches: the
// entry itself or any path under it.
func changedUnder(changed map[string]bool, entry string) bool {
	if len(changed) == 0 {
		return false
	}
	for rel := range changed {
		if pathUnder(rel, entry) {
			return true
		}
	}
	return false
}
