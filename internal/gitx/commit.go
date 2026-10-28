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
