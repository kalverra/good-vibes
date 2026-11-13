// Package gitx wraps the git commands good-vibes needs. It shells out to git
// rather than linking a library, so it behaves exactly like the user's git.
package gitx

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// timeout bounds one git call so a stuck git cannot hang a command.
const timeout = 30 * time.Second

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
	isRepo    memo[bool]
	root      memo[string]
	commonDir memo[string]
	prefix    memo[string]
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
	out, err := r.run("status", "--porcelain", "-z", "--untracked-files=all")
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

// LastChangeDate returns the newest commit date across paths, which are
// project-relative. ok is false when none of the paths has a commit.
func (r *Repo) LastChangeDate(paths []string) (time.Time, bool, error) {
	if len(paths) == 0 {
		return time.Time{}, false, nil
	}
	if !r.IsRepo() {
		return time.Time{}, false, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	if _, err := r.run("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return time.Time{}, false, nil //nolint:nilerr // no commits yet is not a failure
	}
	out, err := r.run(append([]string{"log", "-1", "--format=%cs", "--"}, paths...)...)
	if err != nil {
		return time.Time{}, false, err
	}
	value := strings.TrimSpace(string(out))
	if value == "" {
		return time.Time{}, false, nil
	}
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("parse git date %q: %w", value, err)
	}
	return date, true, nil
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
	r.calls.Add(1)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // arguments are fixed subcommands, not shell input
	cmd.Dir = r.Dir
	if len(extra) > 0 {
		cmd.Env = append(os.Environ(), extra...)
	}
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			return nil, fmt.Errorf(
				"git %s: %w: %s",
				strings.Join(args, " "),
				err,
				strings.TrimSpace(string(exitErr.Stderr)),
			)
		}
		return nil, fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return out, nil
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
