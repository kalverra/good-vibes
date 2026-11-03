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
	"time"
)

// timeout bounds one git call so a stuck git cannot hang a command.
const timeout = 30 * time.Second

// Repo is a project directory inside a git work tree.
type Repo struct {
	Dir string
}

// New returns a repo rooted at dir.
func New(dir string) *Repo {
	return &Repo{Dir: dir}
}

// IsRepo reports whether dir is inside a git work tree.
func (r *Repo) IsRepo() bool {
	_, err := r.run("rev-parse", "--is-inside-work-tree")
	return err == nil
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
	out, err := r.run("rev-parse", "--show-prefix")
	if err != nil {
		return "", err
	}
	return strings.TrimSuffix(strings.TrimSpace(string(out)), "/"), nil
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
