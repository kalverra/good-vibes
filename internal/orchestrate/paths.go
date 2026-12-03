package orchestrate

import (
	"path"
	"slices"
	"strings"
)

// ChangedPaths lists the paths that differ between two trees. A nil function
// skips path classification.
type ChangedPaths func(fromTree, toTree string) ([]string, error)

// ClassifyPaths returns the commit type implied by a commit's changed paths when
// every path falls in the same class. It returns the empty type for no paths, a
// mix of classes, or a path outside the table. An overlapping path counts for the
// more specific class, in the order test, ci, build, docs.
func ClassifyPaths(paths []string) CommitType {
	if len(paths) == 0 {
		return ""
	}
	kind := CommitType("")
	for _, raw := range paths {
		pathKind := classifyPath(raw)
		if pathKind == "" {
			return ""
		}
		if kind == "" {
			kind = pathKind
			continue
		}
		if kind != pathKind {
			return ""
		}
	}
	return kind
}

// pathClass is one row of the classification table. Classes are listed from the
// most to the least specific so an overlapping path keeps the narrower class.
type pathClass struct {
	kind  CommitType
	match func(string) bool
}

var pathClasses = []pathClass{
	{kind: CommitTest, match: matchTestPath},
	{kind: CommitCI, match: matchCIPath},
	{kind: CommitBuild, match: matchBuildPath},
	{kind: CommitDocs, match: matchDocsPath},
}

// classifyPath returns the first class that matches path.
func classifyPath(raw string) CommitType {
	cleaned := cleanPath(raw)
	for _, class := range pathClasses {
		if class.match(cleaned) {
			return class.kind
		}
	}
	return ""
}

// cleanPath drops leading ./ segments so a path from a working-tree diff
// classifies the same as one from a tree diff.
func cleanPath(p string) string {
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	return p
}

func matchTestPath(p string) bool {
	if hasDirSegment(p, "testdata", "test", "tests") {
		return true
	}
	base := path.Base(p)
	return matchName(base, "*_test.*") || matchName(base, "*.test.*") || matchName(base, "*.spec.*")
}

func matchCIPath(p string) bool {
	return hasPathPrefix(p, ".github/workflows/", ".circleci/") || p == ".gitlab-ci.yml"
}

func matchBuildPath(p string) bool {
	base := path.Base(p)
	switch base {
	case "go.mod", "go.sum", "go.work.sum", "package.json", "pyproject.toml",
		"package-lock.json", "npm-shrinkwrap.json", "yarn.lock", "pnpm-lock.yaml",
		"bun.lock", "bun.lockb", "Gemfile.lock", "Cargo.lock", "poetry.lock",
		"composer.lock", "Pipfile.lock", "uv.lock", "flake.lock", "mix.lock",
		"Podfile.lock", "pubspec.lock", "deno.lock", "gradle.lockfile",
		"packages.lock.json":
		return true
	}
	return matchName(base, "Cargo.*") || matchName(base, "requirements*.txt")
}

func matchDocsPath(p string) bool {
	return strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".mdx") || hasPathPrefix(p, "docs/")
}

// hasPathPrefix reports whether p sits under any of the given directory
// prefixes.
func hasPathPrefix(p string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}

// hasDirSegment reports whether any directory in p is one of names. It matches
// testdata and test directories at any depth, as Go and most test layouts use
// them.
func hasDirSegment(p string, names ...string) bool {
	dirs := strings.Split(p, "/")
	if len(dirs) <= 1 {
		return false
	}
	for _, dir := range dirs[:len(dirs)-1] {
		if slices.Contains(names, dir) {
			return true
		}
	}
	return false
}

// matchName applies a single-segment glob to a file name. A malformed pattern
// matches nothing.
func matchName(name, pattern string) bool {
	ok, err := path.Match(pattern, name)
	return err == nil && ok
}
