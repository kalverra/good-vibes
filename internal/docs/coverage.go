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
	if IsADR(doc) {
		add("covers", "a decision doc is history; it does not cover code")
		return
	}
	lintPlainPaths("covers", doc.Meta.Covers, add, func(clean string) {
		if _, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(clean))); err == nil {
			return
		}
		// A path this change deleted must be dropped from the doc that covers
		// it now, even though the diff did not edit the doc. Drift from before
		// the change keeps the existing level, like every other rule.
		severity := severityFor(doc.Rel, cfg.Lint, opts.Changed)
		if changedUnder(opts.Changed, clean) {
			severity = changedSeverity(cfg.Lint)
		}
		addAt("covers", fmt.Sprintf("%q does not exist", clean), severity)
	})
}

// lintTouched checks the touched entries on one doc. Only decision docs may
// carry touched, and entries are checked for path shape and uniqueness without
// checking disk existence so history stays valid when code moves or is deleted.
func lintTouched(doc *Doc, add func(rule, message string)) {
	if len(doc.Meta.Touched) == 0 {
		return
	}
	if !IsADR(doc) {
		add("touched", "only decision docs record touched paths; use covers instead")
		return
	}
	lintPlainPaths("touched", doc.Meta.Touched, add, nil)
}

// lintPlainPaths validates a list of plain, unique project-relative paths for
// rule and calls onValid for each valid unique cleaned entry.
func lintPlainPaths(
	rule string,
	entries []string,
	add func(rule, message string),
	onValid func(clean string),
) {
	seen := make(map[string]bool, len(entries))
	for _, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			add(rule, "empty entry: name a project-relative path")
			continue
		}
		if problem := plainPathProblem(rule, entry); problem != "" {
			add(rule, fmt.Sprintf("%q: %s", entry, problem))
			continue
		}
		clean := path.Clean(entry)
		if seen[clean] {
			add(rule, fmt.Sprintf("%q is listed twice", clean))
			continue
		}
		seen[clean] = true
		if onValid != nil {
			onValid(clean)
		}
	}
}

// coversProblem returns why an entry is not a plain project-relative path, or
// an empty string when it is one.
func coversProblem(entry string) string {
	return plainPathProblem("covers", entry)
}

// CleanPlainPath validates raw as a plain project-relative slash path using
// the same rules as covers and touched, returning the cleaned path and true on
// success.
func CleanPlainPath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", false
	}
	slashed := filepath.ToSlash(trimmed)
	if plainPathProblem("path", slashed) != "" {
		return "", false
	}
	return path.Clean(slashed), true
}

// plainPathProblem returns why an entry is not a plain project-relative path,
// or an empty string when it is one.
func plainPathProblem(rule, entry string) string {
	switch {
	case strings.ContainsAny(entry, "*?[{"):
		return rule + " entries are plain paths, not globs"
	case strings.HasPrefix(entry, "/"):
		return rule + " entries are project-relative, not absolute"
	}
	clean := path.Clean(entry)
	if escapesRoot(clean) {
		return rule + " entry leaves the project"
	}
	if clean == "." {
		return rule + " entry must name a path under the project root"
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

// Detail renders the covers entries the diff hit and the paths under them. A
// path relative to its entry stays short; a direct hit shows the entry name.
func (d ImpactDoc) Detail() string {
	parts := make([]string, 0, len(d.Entries))
	for _, entry := range d.Entries {
		hits := make([]string, 0, len(d.Changed))
		for _, changed := range d.Changed {
			switch {
			case changed == entry:
				hits = append(hits, path.Base(changed))
			case strings.HasPrefix(changed, entry+"/"):
				hits = append(hits, strings.TrimPrefix(changed, entry+"/"))
			}
		}
		if len(hits) == 0 {
			parts = append(parts, entry)
			continue
		}
		parts = append(parts, entry+": "+strings.Join(hits, ", "))
	}
	return strings.Join(parts, "; ")
}

// Impact returns the docs to re-check for a set of changed paths, sorted by
// Rel. A doc is on the list when a changed path equals one of its covers
// entries or sits under one, and the diff did not edit the doc itself. Decision
// docs are history and never appear, and a generated doc stays off too because
// the drift check already proves it true. The function is pure: the same scan
// and paths give the same list.
func (s Scan) Impact(changed []string) []ImpactDoc {
	changedSet, paths := normalizePaths(changed)
	if len(paths) == 0 {
		return nil
	}
	var impact []ImpactDoc
	for _, doc := range s.Docs {
		if IsADR(doc) || doc.Meta.Generated || changedSet[doc.Rel] {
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

// CoverageReport is the coverage of tracked code directories by doc covers
// entries. Total counts the directories the report considered after its skips;
// Uncovered lists the ones no doc reaches, sorted.
type CoverageReport struct {
	Uncovered []string
	Total     int
}

// Coverage lists code directories no doc's covers entries reach. A code
// directory is one that holds at least one tracked file directly. The docs
// root, the change folder, hidden folders, and docs.coverage.ignore globs are
// skipped. An entry covers its own directory and everything under it; a file
// entry covers the directory that holds it. The report is advice: a gap never
// fails a command.
func (s Scan) Coverage(tracked []string, cfg config.Config) CoverageReport {
	docsRoot := coveragePath(cfg.Docs.Root, "docs")
	changeDir := coveragePath(cfg.Change.Dir, "changes")
	ignores := cfg.Docs.Coverage.Ignores()

	dirs := make(map[string]bool)
	for _, file := range tracked {
		clean := path.Clean(strings.TrimSpace(file))
		if clean == "" || clean == "." {
			continue
		}
		dir := path.Dir(clean)
		if dir == "." {
			continue
		}
		dirs[dir] = true
	}

	entries := s.coverageEntries()
	report := CoverageReport{}
	for dir := range dirs {
		if coverageSkipped(dir, docsRoot, changeDir, ignores) {
			continue
		}
		report.Total++
		if !dirCovered(dir, entries) {
			report.Uncovered = append(report.Uncovered, dir)
		}
	}
	sort.Strings(report.Uncovered)
	return report
}

// coveragePath cleans a configured folder and falls back when it is empty.
func coveragePath(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return path.Clean(value)
}

// coverageSkipped reports whether the report ignores a directory.
func coverageSkipped(dir, docsRoot, changeDir string, ignores []string) bool {
	if dir == "." {
		return true
	}
	for segment := range strings.SplitSeq(dir, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	if pathUnder(dir, docsRoot) || pathUnder(dir, changeDir) {
		return true
	}
	return excludedPath(dir, ignores)
}

// coverageEntry is one covers entry that exists, and whether it names a
// directory. A missing entry covers nothing until lint has it fixed.
type coverageEntry struct {
	path string
	dir  bool
}

// coverageEntries collects the covers entries from every doc that can cover
// code. Decision docs are history and stay off the report.
func (s Scan) coverageEntries() []coverageEntry {
	seen := make(map[string]bool)
	var entries []coverageEntry
	for _, doc := range s.Docs {
		if IsADR(doc) {
			continue
		}
		for _, raw := range doc.Meta.Covers {
			clean := path.Clean(strings.TrimSpace(raw))
			if clean == "" || clean == "." || seen[clean] {
				continue
			}
			seen[clean] = true
			info, err := os.Stat(filepath.Join(s.ProjectDir, filepath.FromSlash(clean)))
			if err != nil {
				continue
			}
			entries = append(entries, coverageEntry{path: clean, dir: info.IsDir()})
		}
	}
	return entries
}

// dirCovered reports whether an entry reaches dir. A directory entry covers
// itself and every path under it; a file entry covers its own directory.
func dirCovered(dir string, entries []coverageEntry) bool {
	for _, entry := range entries {
		if entry.dir {
			if pathUnder(dir, entry.path) {
				return true
			}
			continue
		}
		if path.Dir(entry.path) == dir {
			return true
		}
	}
	return false
}
