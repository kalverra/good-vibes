package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/publish"
)

// signProbeTimeout bounds the signing probe. It is longer than a configured
// pre-check because a person may answer a pinentry prompt.
const signProbeTimeout = 30 * time.Second

// savedRecipeRun loads the run a resume will continue, so the built-in checks
// follow the recipe that run saved. A load error is left for the claim to
// report with its own message.
func savedRecipeRun(opts Options, runs *Store) *Run {
	if opts.Plan == nil {
		return nil
	}
	run, err := runs.Resumable(opts.Slug, opts.Plan.RunID)
	if err != nil {
		return nil
	}
	return run
}

// recipeChecks returns the readiness checks a run's ship recipe needs. They
// cover the whole recipe, not just the next step, so a missing key, login, or
// base branch stops the run before it starts instead of at the end.
func recipeChecks(opts Options, run *Run) []implement.BuiltinCheck {
	recipe := PolicyFor(run, opts.Config).Ship
	if len(recipe) == 0 {
		return nil
	}
	needed := map[string]bool{}
	for _, step := range recipe {
		switch step {
		case config.ShipSign:
			needed["sign"] = true
		case config.ShipPR:
			needed["pr"] = true
		case config.ShipMerge:
			needed["base"] = true
		case config.ShipPush:
			needed["base"] = true
			needed["upstream"] = true
		}
	}
	if opts.Config.Implement.Commit == config.CommitSign {
		needed["sign"] = true
	}

	repo := gitx.New(opts.ProjectDir)
	base := shipBaseBranch(run, repo)
	checks := make([]implement.BuiltinCheck, 0, 4)
	if needed["sign"] {
		checks = append(checks, implement.BuiltinCheck{
			Name:   "signing key",
			Remedy: "Set user.signingkey and gpg.format, or load the key into the agent.",
			Run: func(ctx context.Context) error {
				probeCtx, cancel := context.WithTimeout(ctx, signProbeTimeout)
				defer cancel()
				return repo.SignProbe(probeCtx)
			},
		})
	}
	if needed["pr"] {
		checks = append(checks, implement.BuiltinCheck{
			Name:   "publish provider",
			Remedy: "Run gh auth login, add a remote, or set publish.base.",
			Run: func(ctx context.Context) error {
				return checkPublishProvider(ctx, opts, repo)
			},
		})
	}
	if needed["base"] {
		checks = append(checks, implement.BuiltinCheck{
			Name:   "base branch",
			Remedy: "Check out the base branch.",
			Run: func(context.Context) error {
				return checkBaseBranch(repo, base)
			},
		})
	}
	if needed["upstream"] {
		checks = append(checks, implement.BuiltinCheck{
			Name:   "base upstream",
			Remedy: "Set an upstream for the base branch.",
			Run: func(context.Context) error {
				return checkBaseUpstream(repo, base)
			},
		})
	}
	return checks
}

// shipBaseBranch names the branch a merge or push lands on. A saved run keeps
// the branch it started from; a new run uses the branch checked out now, which
// is what setup records.
func shipBaseBranch(run *Run, repo *gitx.Repo) string {
	if run != nil && strings.TrimSpace(run.BaseBranch) != "" {
		return strings.TrimSpace(run.BaseBranch)
	}
	branch, err := repo.CurrentBranch()
	if err != nil {
		return ""
	}
	return branch
}

// checkPublishProvider verifies the forge login, a remote, and a base branch
// before a run reserves a worktree for a pull request that cannot open.
func checkPublishProvider(ctx context.Context, opts Options, repo *gitx.Repo) error {
	if opts.Provider == nil {
		return errors.New(`no publish provider is configured; set publish.provider = "github"`)
	}
	if err := opts.Provider.EnsureReady(ctx, opts.ProjectDir); err != nil {
		return err
	}
	remote := shipRemote(opts.Config.Publish)
	if _, ok := repo.RemoteURL(remote); !ok {
		return fmt.Errorf("no %q remote", remote)
	}
	base, err := publish.ResolveBaseLocal(
		repo,
		publish.Candidate{Slug: opts.Slug},
		publish.PlanOptions{ConfigBase: opts.Config.Publish.Base, Remote: remote},
		"",
	)
	if err != nil {
		return err
	}
	exists, err := branchExists(repo, remote, base)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("base branch %q not found", base)
	}
	return nil
}

// checkBaseBranch verifies a merge has somewhere to land. A detached main
// checkout has no branch for the run to fast-forward. It does not check which
// branch is checked out now, because a person can switch during the run; the
// ship-time merge step refuses a checkout that is not the saved base branch.
func checkBaseBranch(repo *gitx.Repo, base string) error {
	if base == "" {
		return errors.New("the main checkout has no current branch")
	}
	if _, ok, err := repo.RefHash("refs/heads/" + base); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("base branch %q does not exist", base)
	}
	return nil
}

// checkBaseUpstream verifies a push has a tracked branch to update.
func checkBaseUpstream(repo *gitx.Repo, base string) error {
	if base == "" {
		return errors.New("the main checkout has no current branch")
	}
	if _, ok, err := repo.UpstreamOf(base); err != nil {
		return err
	} else if !ok {
		return fmt.Errorf("base branch %q has no upstream", base)
	}
	return nil
}

// branchExists reports whether base exists locally or as a remote-tracking
// ref for remote.
func branchExists(repo *gitx.Repo, remote, base string) (bool, error) {
	if base == "" {
		return false, nil
	}
	for _, ref := range []string{"refs/heads/" + base, "refs/remotes/" + remote + "/" + base} {
		_, ok, err := repo.RefHash(ref)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// shipRemote is the remote a ship step pushes to.
func shipRemote(cfg config.PublishConfig) string {
	if remote := strings.TrimSpace(cfg.Remote); remote != "" {
		return remote
	}
	return "origin"
}
