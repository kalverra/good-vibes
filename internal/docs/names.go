package docs

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/bmatcuk/doublestar/v4"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
)

// pathSuffix matches a trailing line number or anchor on a path span, such as
// internal/cli/cli.go:42 or docs/reference/config.md#keys.
var pathSuffix = regexp.MustCompile(`(?:#.*|:\d+(?::\d+)?)$`)

// lintNames checks the paths named in code spans against the tree. A span is a
// candidate only when it looks like a path and its first segment exists at the
// project root, which keeps prose examples such as owner/repo or llms.txt out.
func lintNames(
	doc *Doc,
	projectDir string,
	cfg config.DocsConfig,
	changeDir string,
	add func(rule, message string),
) {
	if excludedPath(doc.Rel, cfg.Names.Exclude) {
		return
	}
	ignores := cfg.Names.PathIgnores(changeDir)
	for _, span := range markdown.CodeSpans(doc.Body) {
		candidate := pathCandidate(span.Text)
		if candidate == "" {
			continue
		}
		rel, ok := resolveDocPath(projectDir, doc.Rel, candidate)
		if !ok || excludedPath(rel, ignores) {
			continue
		}
		if _, err := os.Stat(filepath.Join(projectDir, filepath.FromSlash(rel))); err == nil {
			continue
		}
		add("names-path", fmt.Sprintf("line %d: path %q does not exist", span.Line, candidate))
	}
}

// pathCandidate returns the path a span names, or an empty string when the
// span is not path-shaped. Placeholders, globs, URLs, home paths, flags, and
// prose with spaces are not paths.
func pathCandidate(span string) string {
	candidate := strings.TrimSpace(span)
	switch {
	case candidate == "",
		strings.ContainsAny(candidate, " \t\n"),
		strings.ContainsAny(candidate, "<>*{}$~,"),
		strings.Contains(candidate, "://"),
		strings.HasPrefix(candidate, "mailto:"),
		strings.HasPrefix(candidate, "www."),
		strings.HasPrefix(candidate, "/"),
		strings.HasPrefix(candidate, "-"):
		return ""
	}
	candidate = pathSuffix.ReplaceAllString(candidate, "")
	if candidate == "" || candidate == "." || candidate == ".." {
		return ""
	}
	if !strings.Contains(candidate, "/") && !hasExtension(candidate) {
		return ""
	}
	return candidate
}

// hasExtension reports whether the last segment of a path has a file
// extension. A leading dot is not an extension, so .good-vibes is not a file.
func hasExtension(candidate string) bool {
	base := path.Base(candidate)
	dot := strings.LastIndexByte(base, '.')
	return dot > 0 && dot < len(base)-1
}

// resolveDocPath returns the project-relative path a candidate names. It tries
// the project root first, then the doc's folder for a candidate that starts
// with ./ or ../. The bool is false when neither resolution is plausible,
// because the first segment does not exist or the path escapes the project.
func resolveDocPath(projectDir, docRel, candidate string) (string, bool) {
	slash := filepath.ToSlash(candidate)
	rootRel := path.Clean(slash)
	if !escapesRoot(rootRel) && rootSegmentExists(projectDir, rootRel) {
		return rootRel, true
	}
	if strings.HasPrefix(slash, "./") || strings.HasPrefix(slash, "../") {
		docRelPath := path.Clean(path.Join(path.Dir(docRel), slash))
		if !escapesRoot(docRelPath) && rootSegmentExists(projectDir, docRelPath) {
			return docRelPath, true
		}
	}
	return "", false
}

// escapesRoot reports whether a project-relative path leaves the project.
func escapesRoot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel)
}

// rootSegmentExists reports whether the first segment of a path exists at the
// project root. It is the heuristic that tells internal/cli/cli.go from
// owner/repo without a list of known paths.
func rootSegmentExists(projectDir, rel string) bool {
	first, _, _ := strings.Cut(rel, "/")
	if first == "" || first == "." || first == ".." {
		return false
	}
	_, err := os.Stat(filepath.Join(projectDir, first))
	return err == nil
}

// excludedPath reports whether a project-relative path matches one of the
// globs. A bad glob cannot match; config validation rejects one first.
func excludedPath(rel string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := doublestar.Match(pattern, rel)
		if err == nil && matched {
			return true
		}
	}
	return false
}
