package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// CommitPlan is one commit for a replay: a tree, its message, and the date to
// stamp on it. A date makes replay deterministic, so repeating the same plans
// produces the same commit hashes.
type CommitPlan struct {
	Tree    string
	Message string
	Date    string
}

// ChangedPaths returns the paths that differ between two trees, reading the
// trees directly. It ignores renames, so both the old and the new name of a moved
// file appear as ordinary changes. The NUL form keeps paths raw and unquoted.
// Worktree methods delegate here, so every caller reads paths one way.
func (r *Repo) ChangedPaths(from, to string) ([]string, error) {
	out, err := r.run("diff-tree", "-r", "--name-only", "--no-renames", "-z", from, to)
	if err != nil {
		return nil, err
	}
	var paths []string
	for path := range strings.SplitSeq(string(out), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// Replay builds a linear history from base using the plan trees and points
// branch at the last commit. It creates commit objects only and never touches
// the index or a checkout. Running it again rebuilds the same history, so it
// is safe to repeat after changing the signing setting or grouping.
func (r *Repo) Replay(branch, base string, plans []CommitPlan, sign bool) (string, error) {
	if branch == "" {
		return "", errors.New("replay needs a branch")
	}
	if base == "" {
		return "", errors.New("replay needs a base commit")
	}
	if len(plans) == 0 {
		return "", errors.New("replay needs at least one commit")
	}
	parent := base
	for i, plan := range plans {
		if plan.Tree == "" {
			return "", fmt.Errorf("replay commit %d has no tree", i+1)
		}
		if strings.TrimSpace(plan.Message) == "" {
			return "", fmt.Errorf("replay commit %d has no message", i+1)
		}
		args := []string{"commit-tree", plan.Tree, "-p", parent}
		if sign {
			args = append(args, "-S")
		}
		args = append(args, "-m", plan.Message)
		var env []string
		if plan.Date != "" {
			env = []string{"GIT_AUTHOR_DATE=" + plan.Date, "GIT_COMMITTER_DATE=" + plan.Date}
		}
		commit, err := r.trimmedEnv(env, args...)
		if err != nil {
			return "", fmt.Errorf("replay commit %d: %w", i+1, err)
		}
		parent = commit
	}
	ref := "refs/heads/" + branch
	if _, err := r.run("update-ref", ref, parent); err != nil {
		return "", fmt.Errorf("point %s at replay: %w", branch, err)
	}
	return parent, nil
}

// CommitTree writes a commit object for tree with parent and message. It writes
// no ref, so a caller can decide when to move one. An empty parent writes a root
// commit.
func (r *Repo) CommitTree(tree, parent, message string) (string, error) {
	if strings.TrimSpace(tree) == "" {
		return "", errors.New("commit tree needs a tree")
	}
	if strings.TrimSpace(message) == "" {
		return "", errors.New("commit tree needs a message")
	}
	args := []string{"commit-tree", tree}
	if strings.TrimSpace(parent) != "" {
		args = append(args, "-p", parent)
	}
	args = append(args, "-m", message)
	commit, err := r.trimmed(args...)
	if err != nil {
		return "", fmt.Errorf("write commit for tree %s: %w", tree, err)
	}
	return commit, nil
}

// UpdateRef points ref at commit. It never checks out or moves HEAD.
func (r *Repo) UpdateRef(ref, commit string) error {
	if strings.TrimSpace(ref) == "" {
		return errors.New("update ref needs a ref")
	}
	if strings.TrimSpace(commit) == "" {
		return errors.New("update ref needs a commit")
	}
	if _, err := r.run("update-ref", ref, commit); err != nil {
		return fmt.Errorf("point %s at %s: %w", ref, commit, err)
	}
	return nil
}

// DeleteRefsWithPrefix deletes every ref under prefix, for example
// "refs/good-vibes/rate-limit-api/". It returns the number of refs deleted and
// treats a prefix with no refs as success.
func (r *Repo) DeleteRefsWithPrefix(prefix string) (int, error) {
	if prefix == "" {
		return 0, errors.New("delete refs needs a prefix")
	}
	out, err := r.trimmed("for-each-ref", "--format=%(refname)", prefix)
	if err != nil {
		return 0, err
	}
	if out == "" {
		return 0, nil
	}
	refs := strings.Split(out, "\n")
	for _, ref := range refs {
		if _, err := r.run("update-ref", "-d", ref); err != nil {
			return 0, fmt.Errorf("delete ref %s: %w", ref, err)
		}
	}
	return len(refs), nil
}

// MergeBranch merges branch into the current checkout, preferring --ff-only
// and falling back to --no-edit when histories have diverged. A conflict
// aborts the merge so the main tree is never left half merged, and the
// conflicted paths come back with the error.
func (r *Repo) MergeBranch(branch string) ([]string, error) {
	if branch == "" {
		return nil, errors.New("merge needs a branch")
	}
	if _, err := r.run("merge", "--ff-only", branch); err == nil {
		return nil, nil
	}
	if _, err := r.run("merge", "--no-edit", branch); err != nil {
		conflicts, listErr := r.conflictedPaths()
		if listErr != nil {
			return nil, fmt.Errorf("merge %s: %w", branch, err)
		}
		if len(conflicts) == 0 {
			return nil, fmt.Errorf("merge %s: %w", branch, err)
		}
		if abortErr := r.abortMerge(); abortErr != nil {
			return conflicts, fmt.Errorf("merge %s: %w; abort: %w", branch, err, abortErr)
		}
		return conflicts, fmt.Errorf("merge %s: %w", branch, err)
	}
	return nil, nil
}

// FastForward moves the current checkout forward to branch and reports whether
// it could. It never writes a merge commit: when the histories have diverged it
// returns false and leaves the tree alone, so the caller can ask a person
// instead of rewriting history nobody asked to rewrite.
func (r *Repo) FastForward(branch string) (bool, error) {
	if branch == "" {
		return false, errors.New("fast-forward needs a branch")
	}
	ahead, err := r.IsAncestor("HEAD", branch)
	if err != nil {
		return false, err
	}
	if !ahead {
		return false, nil
	}
	if _, err := r.run("merge", "--ff-only", branch); err != nil {
		return false, fmt.Errorf("fast-forward %s: %w", branch, err)
	}
	return true, nil
}

// conflictedPaths returns the repo-relative paths left unmerged by a failed
// merge.
func (r *Repo) conflictedPaths() ([]string, error) {
	out, err := r.run("diff", "--name-only", "--diff-filter=U", "-z")
	if err != nil {
		return nil, err
	}
	var paths []string
	for field := range strings.SplitSeq(string(out), "\x00") {
		if field != "" {
			paths = append(paths, field)
		}
	}
	return paths, nil
}

// abortMerge cancels a conflicted merge and restores the tree to HEAD.
func (r *Repo) abortMerge() error {
	_, err := r.run("merge", "--abort")
	return err
}

// Checkout switches the repository's working tree to branch.
func (r *Repo) Checkout(branch string) error {
	if branch == "" {
		return errors.New("checkout needs a branch")
	}
	if _, err := r.run("checkout", branch); err != nil {
		return fmt.Errorf("checkout %s: %w", branch, err)
	}
	return nil
}

// DeleteMergedBranch deletes branch with `git branch -d` when it exists, is not
// the current branch, and is an ancestor of HEAD. It reports whether the branch
// was deleted.
func (r *Repo) DeleteMergedBranch(branch string) (bool, error) {
	if branch == "" {
		return false, nil
	}
	if _, ok, err := r.RefHash("HEAD"); err != nil {
		return false, err
	} else if !ok {
		return false, nil
	}
	current, err := r.CurrentBranch()
	if err != nil {
		return false, err
	}
	if current == branch {
		return false, nil
	}
	exists, err := r.refExists("refs/heads/" + branch)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}
	merged, err := r.isAncestor(branch, "HEAD")
	if err != nil {
		return false, err
	}
	if !merged {
		return false, nil
	}
	if _, err := r.run("branch", "-d", branch); err != nil {
		return false, fmt.Errorf("delete branch %s: %w", branch, err)
	}
	return true, nil
}

// isAncestor reports whether ancestor is reachable from descendant.
func (r *Repo) isAncestor(ancestor, descendant string) (bool, error) {
	_, ok, err := r.runOptional("merge-base", "--is-ancestor", ancestor, descendant)
	return ok, err
}
