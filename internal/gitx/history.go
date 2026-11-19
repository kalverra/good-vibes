package gitx

import (
	"path"
	"path/filepath"
	"sort"
	"strings"
)

const historyCommitLimit = "200"

type historyCommit struct {
	hash    string
	subject string
}

// DecisionSlugsForPaths inspects up to the last 200 commits touching paths and
// returns sorted ADR slugs from commits that also modified
// <decisionsDirRel>/<slug>.md or whose subject mentions a known slug.
// Outside a git repository or when HEAD does not exist yet, it returns nil.
func (r *Repo) DecisionSlugsForPaths(paths []string, decisionsDirRel string, knownSlugs []string) ([]string, error) {
	if len(paths) == 0 || !r.IsRepo() {
		return nil, nil
	}
	_, ok, err := r.RefHash("HEAD")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}

	commits, err := r.commitsForPaths(paths)
	if err != nil || len(commits) == 0 {
		return nil, err
	}

	byCommit, err := r.decisionCommits(decisionsDirRel, prefix)
	if err != nil {
		return nil, err
	}

	found := make(map[string]bool)
	for _, c := range commits {
		for _, slug := range byCommit[c.hash] {
			found[slug] = true
		}
		for _, slug := range knownSlugs {
			if slug != "" && strings.Contains(c.subject, slug) {
				found[slug] = true
			}
		}
	}

	slugs := make([]string, 0, len(found))
	for slug := range found {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	return slugs, nil
}

func (r *Repo) commitsForPaths(paths []string) ([]historyCommit, error) {
	args := make([]string, 0, 5+len(paths))
	args = append(args, "log", "-n", historyCommitLimit, "--format=%H\t%s", "--")
	for _, p := range paths {
		args = append(args, filepath.FromSlash(p))
	}
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, args...)
	if err != nil {
		return nil, err
	}
	var commits []historyCommit
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		hash, subject, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		commits = append(commits, historyCommit{hash: hash, subject: subject})
	}
	return commits, nil
}

func (r *Repo) decisionCommits(decisionsDirRel, prefix string) (map[string][]string, error) {
	if decisionsDirRel == "" {
		return nil, nil
	}
	out, err := r.runEnv(
		[]string{"GIT_OPTIONAL_LOCKS=0"},
		"log", "-n", historyCommitLimit, "--name-only", "--format=commit:%H", "--", filepath.FromSlash(decisionsDirRel),
	)
	if err != nil {
		return nil, err
	}

	dirPrefix := path.Clean(decisionsDirRel) + "/"
	byCommit := make(map[string][]string)
	var currentHash string
	for line := range strings.SplitSeq(string(out), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if hash, ok := strings.CutPrefix(trimmed, "commit:"); ok {
			currentHash = hash
			continue
		}
		if currentHash == "" {
			continue
		}
		rel, ok := trimPrefix(prefix, trimmed)
		if !ok || !strings.HasPrefix(rel, dirPrefix) || !strings.HasSuffix(rel, ".md") {
			continue
		}
		slug := strings.TrimSuffix(path.Base(rel), ".md")
		if slug == "" {
			continue
		}
		byCommit[currentHash] = append(byCommit[currentHash], slug)
	}
	return byCommit, nil
}
