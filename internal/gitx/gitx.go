// Package gitx wraps the git commands good-vibes needs. It shells out to git
// rather than linking a library, so it behaves exactly like the user's git.
// The one exception is reading a ref's hash: RefHash, Head, Worktree.Head,
// refExists, and CurrentBranch read the plain files layout under the git dir
// and fall back to git for any other layout, such as reftable, a revision
// expression, or a file they cannot parse.
package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// timeout bounds one git call so a stuck git cannot hang a command.
const timeout = 30 * time.Second

// indexLockRetries bounds how many times a git call waits for another process's
// index lock. A git status or add in the same worktree holds the lock for a
// moment, so a short wait turns a flaky run into a normal one. The delay grows
// linearly, and a lock still held after the last try is a real conflict.
const (
	indexLockRetries = 5
	indexLockDelay   = 100 * time.Millisecond
)

// memo caches one successful lookup. A failed lookup is not remembered, so a
// Repo created before its directory joins a work tree can still notice.
type memo[T any] struct {
	mu    sync.Mutex
	value T
	ok    bool
}

// get returns the cached value, or runs lookup and remembers a success.
func (m *memo[T]) get(lookup func() (T, error)) (T, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ok {
		return m.value, nil
	}
	value, err := lookup()
	if err != nil {
		return value, err
	}
	m.value, m.ok = value, true
	return value, nil
}

// Repo is a project directory inside a git work tree.
type Repo struct {
	Dir string

	// calls counts the git processes this Repo has started. Tests read it to
	// pin a budget per operation.
	calls atomic.Int64

	// probeStage and stageProbe remember what StageAll learned about the run
	// folder. Git answers once per Repo, because the answer holds as long as
	// the worktree does.
	probeStage sync.Once
	stageProbe runDirProbe

	// The shape of the work tree is fixed while the worktree lives, so each
	// lookup runs once and its success is remembered.
	isRepo memo[bool]
	root   memo[string]
	dirs   memo[gitDirs]
	prefix memo[string]
}

// New returns a repo rooted at dir.
func New(dir string) *Repo {
	return &Repo{Dir: dir}
}

// IsRepo reports whether dir is inside a git work tree.
func (r *Repo) IsRepo() bool {
	ok, _ := r.isRepo.get(func() (bool, error) {
		_, err := r.run("rev-parse", "--is-inside-work-tree")
		return err == nil, err
	})
	return ok
}

// ChangedFiles returns project-relative slash paths with staged, unstaged, or
// untracked changes. Files outside the project directory are skipped.
func (r *Repo) ChangedFiles() (map[string]bool, error) {
	changed := map[string]bool{}
	if !r.IsRepo() {
		return changed, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return changed, err
	}
	// GIT_OPTIONAL_LOCKS=0 keeps git from refreshing and rewriting the index
	// while it answers, so a read never collides with another git process over
	// the index lock.
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "status", "--porcelain", "-z", "--untracked-files=all")
	if err != nil {
		return changed, err
	}
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		entry := fields[i]
		if len(entry) < 4 {
			continue
		}
		status, path := entry[:2], entry[3:]
		add := func(candidate string) {
			if rel, ok := trimPrefix(prefix, candidate); ok {
				changed[rel] = true
			}
		}
		add(path)
		// A rename or copy carries the other path in the next field.
		if strings.ContainsAny(status, "RC") && i+1 < len(fields) {
			i++
			add(fields[i])
		}
	}
	return changed, nil
}

// StagedFiles returns sorted project-relative slash paths whose index entry
// differs from HEAD, including additions and removals. A repository with no
// commit yet compares the index with the empty tree.
func (r *Repo) StagedFiles() ([]string, error) {
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}
	// GIT_OPTIONAL_LOCKS=0 keeps git from refreshing and rewriting the index
	// while it answers, so a person's checkout is unchanged by a query.
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		return nil, err
	}
	var files []string
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field == "" {
			continue
		}
		if rel, ok := trimPrefix(prefix, field); ok {
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files, nil
}

// UnstagedFiles returns project-relative slash paths with worktree edits that
// are not in the index. An untracked file has no index entry to compare, so it
// is not in the set.
func (r *Repo) UnstagedFiles() (map[string]bool, error) {
	unstaged := map[string]bool{}
	if !r.IsRepo() {
		return unstaged, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return unstaged, err
	}
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "diff", "--name-only", "-z")
	if err != nil {
		return unstaged, err
	}
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field == "" {
			continue
		}
		if rel, ok := trimPrefix(prefix, field); ok {
			unstaged[rel] = true
		}
	}
	return unstaged, nil
}

// StagePaths adds the given project-relative paths to the index. A missing
// tracked path stages its removal, as git add does.
func (r *Repo) StagePaths(paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	args := append([]string{"add", "--"}, paths...)
	_, err := r.run(args...)
	return err
}

// ChangedFrom returns sorted project-relative slash paths that differ from
// base, including staged, unstaged, and untracked files. An empty base compares
// the working tree with HEAD. It never stages anything, so it is safe in a
// person's checkout.
func (r *Repo) ChangedFrom(base string) ([]string, error) {
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}
	rev := base
	if rev == "" {
		rev = "HEAD"
	}
	changed := map[string]bool{}
	add := func(out []byte) {
		for line := range strings.SplitSeq(string(out), "\n") {
			if line == "" {
				continue
			}
			if rel, ok := trimPrefix(prefix, line); ok {
				changed[rel] = true
			}
		}
	}
	// GIT_OPTIONAL_LOCKS=0 keeps git from refreshing and rewriting the index
	// while it answers, so a person's checkout is unchanged by a query.
	noLocks := []string{"GIT_OPTIONAL_LOCKS=0"}
	diff, err := r.runEnv(noLocks, "diff", "--name-only", rev, "--")
	if err != nil {
		return nil, err
	}
	add(diff)
	// --full-name makes untracked paths repo-relative like diff paths, so one
	// prefix trim handles both.
	others, err := r.runEnv(noLocks, "ls-files", "--others", "--exclude-standard", "--full-name")
	if err != nil {
		return nil, err
	}
	add(others)
	paths := make([]string, 0, len(changed))
	for rel := range changed {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return paths, nil
}

// ChangedBetween returns sorted project-relative slash paths that differ
// between base and head. Files outside the project directory are skipped.
func (r *Repo) ChangedBetween(base, head string) ([]string, error) {
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}
	// GIT_OPTIONAL_LOCKS=0 keeps git from refreshing and rewriting the index
	// while it answers, so a person's checkout is unchanged by a query.
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "diff", "--name-only", "-z", base, head, "--")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field == "" {
			continue
		}
		if rel, ok := trimPrefix(prefix, field); ok {
			seen[rel] = true
		}
	}
	paths := make([]string, 0, len(seen))
	for rel := range seen {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return paths, nil
}

// TrackedFiles returns sorted project-relative slash paths that git tracks. It
// reads the index only, so a person's checkout is unchanged by the query.
func (r *Repo) TrackedFiles() ([]string, error) {
	if !r.IsRepo() {
		return nil, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}
	out, err := r.runEnv([]string{"GIT_OPTIONAL_LOCKS=0"}, "ls-files", "--full-name")
	if err != nil {
		return nil, err
	}
	files := make(map[string]bool)
	for line := range strings.SplitSeq(string(out), "\n") {
		if line == "" {
			continue
		}
		if rel, ok := trimPrefix(prefix, line); ok {
			files[rel] = true
		}
	}
	paths := make([]string, 0, len(files))
	for rel := range files {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	return paths, nil
}

// RevFiles reads project-relative files at one revision, such as the revision
// publish pushed.
type RevFiles struct {
	repo *Repo
	rev  string
}

// FilesAt returns a FileSource for the project's files at rev. Paths stay
// project-relative, so a project in a repo subfolder reads its own files.
func (r *Repo) FilesAt(rev string) RevFiles {
	return RevFiles{repo: r, rev: rev}
}

// ReadFile returns the file at the adapter's revision. A path missing from that
// revision returns ok == false.
func (f RevFiles) ReadFile(rel string) ([]byte, bool, error) {
	data, err := f.repo.ShowAt(f.rev, rel)
	if err != nil {
		return nil, false, err
	}
	if data == nil {
		return nil, false, nil
	}
	return data, true, nil
}

// List returns every file under dirRel at the adapter's revision, as sorted
// project-relative slash paths. A folder missing from the revision lists
// nothing.
func (f RevFiles) List(dirRel string) ([]string, error) {
	// git reports paths relative to the working directory unless --full-name
	// is set, so running in the project directory gives project-relative paths
	// without a second call to find the project prefix.
	spec := strings.Trim(dirRel, "/")
	args := []string{"ls-tree", "-r", "--name-only", f.rev}
	if spec != "" {
		args = append(args, "--", spec)
	}
	out, err := f.repo.run(args...)
	if err != nil {
		return nil, err
	}
	var files []string
	for line := range strings.SplitSeq(string(out), "\n") {
		if line == "" {
			continue
		}
		files = append(files, line)
	}
	sort.Strings(files)
	return files, nil
}

// ReadFiles returns every file under dirRel at the adapter's revision, keyed by
// project-relative slash path. A folder missing from the revision returns an
// empty map. It lists the tree once, then reads every file with one cat-file
// batch, so a release over many ADRs starts two git processes.
func (f RevFiles) ReadFiles(dirRel string) (map[string][]byte, error) {
	paths, err := f.List(dirRel)
	if err != nil {
		return nil, err
	}
	files := make(map[string][]byte, len(paths))
	if len(paths) == 0 {
		return files, nil
	}
	prefix, err := f.repo.projectPrefix()
	if err != nil {
		return nil, err
	}
	var input strings.Builder
	for _, rel := range paths {
		ref := f.rev + ":" + rel
		if prefix != "" {
			ref = f.rev + ":" + prefix + "/" + rel
		}
		input.WriteString(ref)
		input.WriteByte('\n')
	}
	out, err := f.repo.runEnvInput([]byte(input.String()), nil, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	offset, index := 0, 0
	for offset < len(out) {
		end := bytes.IndexByte(out[offset:], '\n')
		if end < 0 {
			return nil, errors.New("git cat-file --batch: truncated header")
		}
		header := strings.Fields(string(out[offset : offset+end]))
		if len(header) != 3 {
			return nil, fmt.Errorf("git cat-file --batch: malformed header %q", out[offset:offset+end])
		}
		size, err := strconv.Atoi(header[2])
		if err != nil || size < 0 {
			return nil, fmt.Errorf("git cat-file --batch: bad size %q", header[2])
		}
		start := offset + end + 1
		stop := start + size
		if index >= len(paths) {
			return nil, errors.New("git cat-file --batch: more entries than requested")
		}
		if stop > len(out) {
			return nil, fmt.Errorf("git cat-file --batch: short body for %s", paths[index])
		}
		files[paths[index]] = out[start:stop]
		index++
		offset = stop + 1
	}
	return files, nil
}

// PreviousTag returns the nearest tag reachable from rev's first parent, such
// as the tag a release starts from. ok is false when rev has no parent or no
// tag is reachable, and an unknown rev is an error.
func (r *Repo) PreviousTag(rev string) (tag string, ok bool, err error) {
	if strings.TrimSpace(rev) == "" {
		rev = "HEAD"
	}
	if _, ok, err := r.RefHash(rev); err != nil {
		return "", false, err
	} else if !ok {
		return "", false, fmt.Errorf("unknown revision %q", rev)
	}
	out, ok, err := r.runOptional("describe", "--tags", "--abbrev=0", rev+"^")
	if err != nil || !ok {
		return "", false, err
	}
	tag = strings.TrimSpace(string(out))
	return tag, tag != "", nil
}

// ShowHead returns a project-relative file's contents at HEAD. A path that is
// new at HEAD returns nil, so the caller can treat the whole file as an
// addition.
func (r *Repo) ShowHead(path string) ([]byte, error) {
	return r.ShowAt("HEAD", path)
}

// ShowAt returns a project-relative file's contents at a revision, such as a
// commit hash or HEAD. A path that is not in that revision returns nil, so the
// caller can treat the whole file as an addition.
func (r *Repo) ShowAt(rev, path string) ([]byte, error) {
	prefix, err := r.projectPrefix()
	if err != nil {
		return nil, err
	}
	ref := rev + ":" + path
	if prefix != "" {
		ref = rev + ":" + prefix + "/" + path
	}
	out, ok, err := r.runOptional("show", ref)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return out, nil
}

// IsAncestor reports whether commit is an ancestor of other. A commit on an
// unrelated history is not an ancestor. A commit this repository does not know
// is an error, so callers can tell "behind" from "cannot compare".
func (r *Repo) IsAncestor(commit, other string) (bool, error) {
	if _, err := r.run("merge-base", "--is-ancestor", commit, other); err != nil {
		// Exit status 1 is git's answer for "not an ancestor". Anything else,
		// such as an unknown object, is a real failure to compare.
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok && exitErr.ExitCode() == 1 {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// MergeBase returns the best common ancestor of two commits, which is where a
// pull request branch left the base it was squashed onto.
func (r *Repo) MergeBase(a, b string) (string, error) {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return "", errors.New("merge-base needs two commits")
	}
	out, err := r.run("merge-base", a, b)
	if err != nil {
		return "", err
	}
	base := strings.TrimSpace(string(out))
	if base == "" {
		return "", fmt.Errorf("merge-base %s %s: no common ancestor", a, b)
	}
	return base, nil
}

// projectPrefix returns the project path relative to the work tree root, in
// slash form, or "" when they are the same directory.
func (r *Repo) projectPrefix() (string, error) {
	return r.prefix.get(func() (string, error) {
		out, err := r.run("rev-parse", "--show-prefix")
		if err != nil {
			return "", err
		}
		return strings.TrimSuffix(strings.TrimSpace(string(out)), "/"), nil
	})
}

// trimPrefix drops the project prefix from a repo-relative path, reporting
// false for paths outside the project.
func trimPrefix(prefix, path string) (string, bool) {
	if prefix == "" {
		return path, true
	}
	rel, ok := strings.CutPrefix(path, prefix+"/")
	return rel, ok
}

// run executes git in the project directory and returns its output.
func (r *Repo) run(args ...string) ([]byte, error) {
	return r.runEnv(nil, args...)
}

// runEnv executes git with extra environment entries, which is how replay
// pins commit dates.
func (r *Repo) runEnv(extra []string, args ...string) ([]byte, error) {
	return r.runEnvInput(nil, extra, args...)
}

// runEnvInput executes git with extra environment entries and an optional
// stdin, so one call can read a list such as check-attr's paths. A call whose
// index is briefly locked by another process waits and tries again.
func (r *Repo) runEnvInput(input []byte, extra []string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var lastErr error
	for attempt := range indexLockRetries {
		if attempt > 0 {
			time.Sleep(indexLockDelay * time.Duration(attempt))
		}
		r.calls.Add(1)
		//nolint:gosec // arguments are fixed subcommands, not shell input
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = r.Dir
		if len(extra) > 0 {
			cmd.Env = append(os.Environ(), extra...)
		}
		if input != nil {
			cmd.Stdin = bytes.NewReader(input)
		}
		out, err := cmd.Output()
		if err == nil {
			return out, nil
		}
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			lastErr = fmt.Errorf(
				"git %s: %w: %s",
				strings.Join(args, " "),
				err,
				strings.TrimSpace(string(exitErr.Stderr)),
			)
			if indexLocked(exitErr.Stderr) {
				continue
			}
			return nil, lastErr
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return nil, lastErr
}

// indexLocked reports whether git failed because another process holds the
// worktree index lock. Git says "Unable to create '.../index.lock': File
// exists" in that case.
func indexLocked(stderr []byte) bool {
	return bytes.Contains(stderr, []byte("index.lock")) &&
		bytes.Contains(stderr, []byte("File exists"))
}

// runOptional runs git and reports a non-zero exit as "not found" rather than
// an error. It is for queries such as `rev-parse --verify --quiet`.
func (r *Repo) runOptional(args ...string) ([]byte, bool, error) {
	r.calls.Add(1)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // arguments are fixed subcommands, not shell input
	cmd.Dir = r.Dir
	out, err := cmd.Output()
	if err == nil {
		return out, true, nil
	}
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
}
