package change

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/markdown"
)

var handoffPhasePattern = regexp.MustCompile(`^phase-\d+\.md$`)

// BuildDoneProvenance derives historical code directories and related living
// doc IDs for a closing change from its changed paths, docs scan, and optional
// change folder (for summary.md's Docs checked section).
func BuildDoneProvenance(
	changesRel, docsRel, slug string,
	scan docs.Scan,
	changedPaths []string,
	ch *Change,
) DoneProvenance {
	return DoneProvenance{
		Touched:  collapseTouchedDirs(changesRel, docsRel, slug, changedPaths),
		Related:  collectRelatedDocIDs(scan, changedPaths, ch),
		BuildsOn: buildsOnIDs(scan, ch),
	}
}

// buildsOnIDs maps each depends_on slug whose ADR exists in the scan to its
// ADR id, keeping depends_on order and dropping blanks and duplicates. A
// dependency with no ADR yet is left out, since lint would not resolve it.
func buildsOnIDs(scan docs.Scan, ch *Change) []string {
	if ch == nil {
		return nil
	}
	proposal, err := ch.LoadProposal()
	if err != nil {
		return nil
	}
	decisions := make(map[string]bool, len(scan.Docs))
	for _, doc := range scan.Docs {
		if doc.Meta.Type == docs.DecisionType && doc.Meta.ID != "" {
			decisions[doc.Meta.ID] = true
		}
	}
	seen := make(map[string]bool, len(proposal.Meta.DependsOn))
	var ids []string
	for _, dep := range proposal.Meta.DependsOn {
		dep = strings.TrimSpace(dep)
		if dep == "" {
			continue
		}
		id := ADRID(dep)
		if !decisions[id] || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids
}

// HandoffFilesTouched extracts project-relative paths from Files touched
// sections across phase-*.md handoffs.
func HandoffFilesTouched(handoffsDir string) []string {
	entries, err := os.ReadDir(handoffsDir)
	if err != nil {
		return nil
	}
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() || !handoffPhasePattern.MatchString(entry.Name()) {
			continue
		}
		//nolint:gosec // entry.Name() is a plain phase-<n>.md filename inside handoffsDir.
		content, err := os.ReadFile(filepath.Join(handoffsDir, entry.Name()))
		if err != nil {
			continue
		}
		section := filesTouchedSection(string(content))
		if section == "" {
			continue
		}
		paths = append(paths, extractBulletPaths(section)...)
	}
	return paths
}

// filesTouchedSection returns the body of a `## Files touched` or
// `**Files touched**` block in a handoff.
func filesTouchedSection(body string) string {
	if section, ok := markdown.SectionBody(body, "Files touched"); ok {
		return section
	}
	var lines []string
	inSection := false
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !inSection {
			if strings.EqualFold(trimmed, "**Files touched**") {
				inSection = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") ||
			(strings.HasPrefix(trimmed, "**") && strings.HasSuffix(trimmed, "**") && len(trimmed) > 4) {
			break
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// collapseTouchedDirs excludes change metadata, .good-vibes, and docs paths,
// collapses each remaining file path to its parent directory (keeping
// top-level files as their filename), deduplicates, and sorts.
func collapseTouchedDirs(changesRel, docsRel, slug string, paths []string) []string {
	changePrefix := path.Join(changesRel, slug)

	seen := map[string]bool{}
	for _, raw := range paths {
		p := cleanRelPath(raw)
		if p == "" {
			continue
		}
		if hasPathPrefix(p, changePrefix) || hasPathPrefix(p, ".good-vibes") {
			continue
		}
		if docsRel != "" && docsRel != "." && hasPathPrefix(p, docsRel) {
			continue
		}
		parent := path.Dir(p)
		if parent == "." {
			parent = p
		}
		seen[parent] = true
	}
	return sortedKeys(seen)
}

// collectRelatedDocIDs returns sorted, unique IDs of non-decision docs whose
// relative path appeared in changedPaths or in the run summary's Docs checked.
func collectRelatedDocIDs(scan docs.Scan, changedPaths []string, ch *Change) []string {
	docPaths := map[string]bool{}
	for _, raw := range changedPaths {
		if p := cleanRelPath(raw); p != "" {
			docPaths[p] = true
		}
	}
	if ch != nil {
		if content, err := os.ReadFile(ch.SummaryPath()); err == nil {
			if section, ok := markdown.SectionBody(string(content), docshape.SummaryDocsChecked); ok {
				for _, p := range extractBulletPaths(section) {
					docPaths[p] = true
				}
			}
		}
	}
	ids := map[string]bool{}
	for _, doc := range scan.Docs {
		if doc.Meta.Type == docs.DecisionType || doc.Meta.ID == "" {
			continue
		}
		if docPaths[doc.Rel] {
			ids[doc.Meta.ID] = true
		}
	}
	return sortedKeys(ids)
}

// extractBulletPaths parses markdown bullet lines for project-relative paths.
func extractBulletPaths(body string) []string {
	var paths []string
	for line := range strings.SplitSeq(body, "\n") {
		trimmed := strings.TrimSpace(line)
		var rest string
		switch {
		case strings.HasPrefix(trimmed, "- "):
			rest = strings.TrimSpace(trimmed[2:])
		case strings.HasPrefix(trimmed, "* "):
			rest = strings.TrimSpace(trimmed[2:])
		default:
			continue
		}
		if rest == "" {
			continue
		}
		var candidate string
		if strings.HasPrefix(rest, "`") {
			if end := strings.Index(rest[1:], "`"); end >= 0 {
				candidate = rest[1 : 1+end]
			}
		} else if fields := strings.Fields(rest); len(fields) > 0 {
			candidate = strings.TrimRight(fields[0], ",;:")
		}
		if strings.EqualFold(candidate, "none") || strings.EqualFold(candidate, "none.") {
			continue
		}
		if p := cleanRelPath(candidate); p != "" {
			paths = append(paths, p)
		}
	}
	return paths
}

// cleanRelPath normalizes a candidate project-relative slash path, returning ""
// for empty, rooted, escaping, or glob-like values (including `{`).
func cleanRelPath(raw string) string {
	clean, ok := docs.CleanPlainPath(raw)
	if !ok {
		return ""
	}
	return clean
}

// hasPathPrefix reports whether p equals prefix or lies under prefix/.
func hasPathPrefix(p, prefix string) bool {
	return p == prefix || strings.HasPrefix(p, prefix+"/")
}

// sortedKeys returns the sorted keys of a non-empty set, or nil when empty.
func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
