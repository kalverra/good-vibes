package publish

import (
	"errors"
	"fmt"
)

// ErrRemoteDiverged reports that the remote branch has commits that are not
// ancestors of the local branch and do not match PublishedHead.
var ErrRemoteDiverged = errors.New("remote branch has diverged")

// PushAction describes what SafePush decided to do for a branch.
type PushAction string

const (
	// PushUpToDate indicates the remote branch already matches the local tip.
	PushUpToDate PushAction = "up-to-date"
	// PushFastForward indicates the branch can be pushed without force.
	PushFastForward PushAction = "fast-forward"
	// PushLease indicates the branch diverged from PublishedHead and requires --force-with-lease.
	PushLease PushAction = "lease-push"
	// PushRefused indicates the remote branch has foreign commits not matching PublishedHead.
	PushRefused PushAction = "refused"
)

// PushPlan captures the inspected local/remote state and push decision.
type PushPlan struct {
	Remote    string
	Branch    string
	LocalSHA  string
	RemoteSHA string
	LeaseSHA  string
	Action    PushAction
}

// PlanPush inspects local and remote refs to decide whether branch can be
// skipped, fast-forward pushed, force-pushed with lease against publishedHead,
// or must be refused to protect foreign remote commits.
func PlanPush(repo GitRepo, remote, branch, publishedHead string) (PushPlan, error) {
	if remote == "" {
		remote = "origin"
	}
	if branch == "" {
		return PushPlan{}, errors.New("branch is required")
	}

	localSHA, ok, err := repo.RefHash("refs/heads/" + branch)
	if err != nil {
		return PushPlan{}, fmt.Errorf("resolve local branch %q: %w", branch, err)
	}
	if !ok || localSHA == "" {
		return PushPlan{}, fmt.Errorf("local branch %q does not exist", branch)
	}

	remoteSHA, exists, err := repo.RemoteBranchSHA(remote, branch)
	if err != nil {
		return PushPlan{}, fmt.Errorf("query remote branch %s/%s: %w", remote, branch, err)
	}

	plan := PushPlan{
		Remote:    remote,
		Branch:    branch,
		LocalSHA:  localSHA,
		RemoteSHA: remoteSHA,
	}

	if !exists || remoteSHA == "" {
		plan.Action = PushFastForward
		return plan, nil
	}
	if remoteSHA == localSHA {
		plan.Action = PushUpToDate
		return plan, nil
	}

	anc, ancErr := repo.IsAncestor(remoteSHA, localSHA)
	if ancErr == nil && anc {
		plan.Action = PushFastForward
		return plan, nil
	}

	if publishedHead != "" && remoteSHA == publishedHead {
		plan.Action = PushLease
		plan.LeaseSHA = remoteSHA
		return plan, nil
	}

	plan.Action = PushRefused
	return plan, fmt.Errorf(
		"%w: %s/%s is at %s (expected %s or an ancestor of %s); pull or reconcile before pushing",
		ErrRemoteDiverged, remote, branch, shortSHA(remoteSHA), expectedDesc(publishedHead), shortSHA(localSHA),
	)
}

// SafePush runs PlanPush and executes the push when needed.
func SafePush(repo GitRepo, remote, branch, publishedHead string) (PushPlan, error) {
	plan, err := PlanPush(repo, remote, branch, publishedHead)
	if err != nil {
		return plan, err
	}
	switch plan.Action {
	case PushUpToDate:
		return plan, nil
	case PushFastForward:
		if err := repo.PushBranch(plan.Remote, plan.Branch, ""); err != nil {
			return plan, fmt.Errorf("push %s to %s: %w", plan.Branch, plan.Remote, err)
		}
		return plan, nil
	case PushLease:
		if err := repo.PushBranch(plan.Remote, plan.Branch, plan.LeaseSHA); err != nil {
			return plan, fmt.Errorf("force-with-lease push %s to %s: %w", plan.Branch, plan.Remote, err)
		}
		return plan, nil
	default:
		return plan, fmt.Errorf("unexpected push action %q", plan.Action)
	}
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func expectedDesc(publishedHead string) string {
	if publishedHead == "" {
		return "no prior published head"
	}
	return shortSHA(publishedHead)
}
