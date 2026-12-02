package gitx

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/provenance"
)

const (
	historyCommitLimit = "200"
	// pureRenameScore is the similarity at or above which a rename entry only
	// moved a file. Git reports a byte-identical move as R100, and a move that
	// rewrites relative Markdown links lands just below that.
	pureRenameScore = 90
)

type historyCommit struct {
	hash    string
	subject string
	body    string
}

// DecisionSlugsForPaths inspects up to the last 200 commits touching paths and
// returns sorted ADR slugs from commits that also modified
// <decisionsDirRel>/<slug>.md, whose subject mentions a known slug, or whose
// body carries a provenance Change or ADR trailer. Outside a git repository or
// when HEAD does not exist yet, it returns nil.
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
		trailers := provenance.Parse(c.body)
		for _, slug := range trailers.Slugs() {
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
	args = append(args, "log", "-n", historyCommitLimit, "--format=%H%x00%s%x00%B%x1e", "--")
	for _, p := range paths {
		args = append(args, filepath.FromSlash(p))
	}
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, args...)
	if err != nil {
		return nil, err
	}
	var commits []historyCommit
	for record := range strings.SplitSeq(string(out), "\x1e") {
		record = strings.TrimSpace(record)
		if record == "" {
			continue
		}
		hash, rest, ok := strings.Cut(record, "\x00")
		if !ok {
			continue
		}
		subject, body, ok := strings.Cut(rest, "\x00")
		if !ok {
			continue
		}
		commits = append(commits, historyCommit{hash: hash, subject: subject, body: body})
	}
	return commits, nil
}

func (r *Repo) decisionCommits(decisionsDirRel, prefix string) (map[string][]string, error) {
	if decisionsDirRel == "" {
		return nil, nil
	}
	out, err := r.runEnv(
		[]string{"GIT_OPTIONAL_LOCKS=0"},
		"log", "-n", historyCommitLimit, "--name-status", "-M", "--format=commit:%H", "--",
		filepath.FromSlash(decisionsDirRel),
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
		fields := strings.Split(trimmed, "\t")
		if len(fields) < 2 {
			continue
		}
		status := fields[0]
		if pureRename(status) {
			// A move touches every ADR in a sync commit. Counting those paths
			// would tie every slug to whatever else the move commit changed.
			continue
		}
		for _, changed := range changedPaths(status, fields[1:]) {
			rel, ok := trimPrefix(prefix, changed)
			if !ok || !strings.HasPrefix(rel, dirPrefix) || !strings.HasSuffix(rel, ".md") {
				continue
			}
			// A moved ADR keeps its slug because lookups key on the base name,
			// whichever area folder now holds it.
			slug := strings.TrimSuffix(path.Base(rel), ".md")
			if slug == "" {
				continue
			}
			byCommit[currentHash] = append(byCommit[currentHash], slug)
		}
	}
	return byCommit, nil
}

// pureRename reports whether a name-status entry moved a file without an edit
// worth treating as a decision change.
func pureRename(status string) bool {
	score, ok := strings.CutPrefix(status, "R")
	if !ok {
		return false
	}
	if score == "" {
		// Git detected a rename but printed no score.
		return true
	}
	n, err := strconv.Atoi(score)
	if err != nil {
		return true
	}
	return n >= pureRenameScore
}

// changedPaths returns the paths a name-status entry covers. A rename below
// the score floor keeps both ends, because either base name may be a known
// slug. A copy keeps only its destination, since the source is unchanged.
func changedPaths(status string, fields []string) []string {
	if strings.HasPrefix(status, "R") {
		return fields
	}
	if strings.HasPrefix(status, "C") && len(fields) > 1 {
		return fields[len(fields)-1:]
	}
	return fields[:1]
}

// FirstAddedDate returns the author date of the first commit that added
// relPath, following renames. It returns ok == false when no commit adds the
// path, such as an uncommitted file, an unborn HEAD, or a project outside a git
// repository. The date is in UTC.
func (r *Repo) FirstAddedDate(relPath string) (time.Time, bool, error) {
	if !r.IsRepo() {
		return time.Time{}, false, nil
	}
	slashPath := path.Clean(filepath.ToSlash(relPath))
	if slashPath == "" || slashPath == "." || slashPath == ".." || strings.HasPrefix(slashPath, "../") {
		return time.Time{}, false, nil
	}
	out, ok, err := r.runOptional(
		// --diff-merges=first-parent makes a merge commit report a file that
		// only the merge result carries, such as a conflict resolution that
		// first introduces the path, so the add is not invisible.
		"log", "--follow", "--diff-filter=A", "--diff-merges=first-parent", "--no-patch", "--format=%aI", "--",
		filepath.FromSlash(slashPath),
	)
	if err != nil || !ok {
		return time.Time{}, false, err
	}
	// git log prints newest first, so the last add it reports is the first
	// commit that added the file.
	var first time.Time
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		date, err := time.Parse(time.RFC3339, line)
		if err != nil {
			return time.Time{}, false, fmt.Errorf("parse author date of %s: %w", slashPath, err)
		}
		first = date
	}
	if first.IsZero() {
		return time.Time{}, false, nil
	}
	return first.UTC(), true, nil
}

// LastCommitWithPath returns the full commit SHA of rev when relPath exists at
// rev, or the most recent commit in rev's history that touched relPath without
// deleting it (e.g. before good-vibes done deleted it). It returns "", false,
// nil when rev does not exist or relPath never existed in rev's history.
func (r *Repo) LastCommitWithPath(rev, relPath string) (string, bool, error) {
	if rev == "" {
		rev = "HEAD"
	}
	slashPath := path.Clean(filepath.ToSlash(relPath))
	if slashPath == "" || slashPath == "." || slashPath == ".." || strings.HasPrefix(slashPath, "../") {
		return "", false, nil
	}

	revHash, ok, err := r.RefHash(rev)
	if err != nil || !ok {
		return "", false, err
	}

	blobPath := slashPath
	if prefix, err := r.projectPrefix(); err == nil && prefix != "" {
		blobPath = prefix + "/" + slashPath
	}
	if _, ok, err := r.BlobAt(revHash, blobPath); err != nil {
		return "", false, err
	} else if ok {
		return revHash, true, nil
	}

	out, ok, err := r.runOptional(
		"log", "-n", "1", "--diff-filter=d", "--format=%H", revHash, "--", filepath.FromSlash(slashPath),
	)
	if err != nil || !ok {
		return "", false, err
	}
	sha := strings.TrimSpace(string(out))
	if sha == "" {
		return "", false, nil
	}
	return sha, true, nil
}
