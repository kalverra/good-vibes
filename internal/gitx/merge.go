package gitx

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// MergeResult is the outcome of a three-way tree merge.
type MergeResult struct {
	// Tree is the merged tree. When Conflicts is not empty, files in it may
	// hold conflict markers.
	Tree string
	// Conflicts lists the repo-relative paths that conflicted.
	Conflicts []string
}

// MergeTrees three-way merges ours and theirs with base as the merge base. It
// writes the merged tree as a git object and leaves every worktree, index, and
// branch untouched, so it is safe to run while other lanes work. Conflict
// markers use zdiff3 style, so they also carry the common ancestor's lines.
//
// A conflict is an outcome, not an error: the result still carries the merged
// tree with conflict markers and the paths that conflicted. An error means git
// could not perform the merge at all.
func (r *Repo) MergeTrees(base, ours, theirs string) (MergeResult, error) {
	if !r.IsRepo() {
		return MergeResult{}, fmt.Errorf("not a git repository: %s", r.Dir)
	}
	if strings.TrimSpace(base) == "" {
		return MergeResult{}, errors.New("merge trees needs a base revision")
	}
	if strings.TrimSpace(ours) == "" {
		return MergeResult{}, errors.New("merge trees needs an ours revision")
	}
	if strings.TrimSpace(theirs) == "" {
		return MergeResult{}, errors.New("merge trees needs a theirs revision")
	}

	// --no-messages keeps file names in the conflict list from sharing output
	// with a prose section that repeats them. -z gives one NUL-separated field
	// per name, so a name with a newline or quote stays one field.
	out, code, stderr, err := r.runStatus(
		"-c",
		"merge.conflictStyle=zdiff3",
		"merge-tree",
		"--write-tree",
		"--name-only",
		"-z",
		"--no-messages",
		"--merge-base="+base,
		ours,
		theirs,
	)
	if err != nil {
		return MergeResult{}, err
	}
	if code != 0 && code != 1 {
		return MergeResult{}, fmt.Errorf(
			"merge %s into %s: git exited %d: %s",
			theirs,
			ours,
			code,
			strings.TrimSpace(stderr),
		)
	}

	fields := strings.Split(string(out), "\x00")
	if len(fields) == 0 || fields[0] == "" {
		return MergeResult{}, fmt.Errorf("merge %s into %s: git wrote no tree", theirs, ours)
	}
	result := MergeResult{Tree: fields[0]}
	for _, field := range fields[1:] {
		if field != "" {
			result.Conflicts = append(result.Conflicts, field)
		}
	}
	return result, nil
}

// runStatus runs git and returns stdout, the exit code, and any stderr. A
// non-zero exit is not itself an error, because merge-tree reports a conflict
// as exit status 1.
func (r *Repo) runStatus(args ...string) (out []byte, code int, stderr string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // arguments are fixed subcommands, not shell input
	cmd.Dir = r.Dir
	out, execErr := cmd.Output()
	if execErr == nil {
		return out, 0, "", nil
	}
	if exitErr, ok := errors.AsType[*exec.ExitError](execErr); ok {
		return out, exitErr.ExitCode(), string(exitErr.Stderr), nil
	}
	return nil, 0, "", fmt.Errorf("git %s: %w", strings.Join(args, " "), execErr)
}
