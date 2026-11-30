package ship

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// Repo is the main checkout for one run. It speaks in landing modes, not run
// fields, so the landing logic never reaches into the run record for git work.
type Repo interface {
	// Inspect reports how a landing in mode would touch the tree.
	Inspect(mode gitx.LandMode) (gitx.LandPreflight, error)
	// Stash saves the given paths so a landing can proceed, and Unstash
	// restores them.
	Stash(message string, paths []string) error
	Unstash() error
	// BackUp moves blockers into the run's main-backup folder and returns it.
	// An empty result means nothing moved.
	BackUp(blockers []gitx.LandBlocker) (string, error)
	// Merge merges branch and returns the conflicting paths.
	Merge(branch string) ([]string, error)
	// FastForward moves the checkout to branch when it can, and reports
	// whether it did.
	FastForward(branch string) (bool, error)
	// Switch checks branch out.
	Switch(branch string) error
	Head() (string, error)
	CurrentBranch() (string, error)
	Push(remote, branch string) error
	// Replay writes the run's checkpoints to its branch.
	Replay(opts orchestrate.MaterializeOptions) (orchestrate.Materialized, error)
}

// Resync syncs a done run with its base branch. It reports the run to use and
// whether the base moved.
type Resync func(ctx context.Context, run *orchestrate.Run) (*orchestrate.Run, bool, error)

// Screen shows the landing screen and returns the action that finished it.
type Screen interface {
	Open(ctx context.Context, opts ScreenOptions) (*ScreenResult, error)
}

// Forge pushes a branch and opens or updates its pull request.
type Forge interface {
	// RunPRLabel names the Open PR row for the run branch against current.
	RunPRLabel(current string) string
	// BranchPRLabel names the Open PR row for the branch a merge landed on.
	BranchPRLabel(current string) string
	OpenRunPR(ctx context.Context) (*PRResult, error)
	OpenBranchPR(ctx context.Context) (*PRResult, error)
}

// GitRepo is the Repo implementation over a real checkout.
type GitRepo struct {
	dir          string
	repo         *gitx.Repo
	run          *orchestrate.Run
	branch       string
	changePrefix string
	changeCopy   map[string]string
	closed       bool
}

// NewGitRepo binds a checkout to one run's branch, change copy, and close
// state, so the landing preflight can tell the run's own files from a person's.
func NewGitRepo(dir string, run *orchestrate.Run) *GitRepo {
	g := &GitRepo{dir: dir, repo: gitx.New(dir), run: run}
	if run != nil {
		g.branch = run.Branch
		g.changePrefix = "changes/" + run.Slug
		g.changeCopy = run.ChangeCopy
		g.closed = run.Close.Closed()
	}
	return g
}

// Inspect reports how a landing in mode would touch the tree.
func (g *GitRepo) Inspect(mode gitx.LandMode) (gitx.LandPreflight, error) {
	return g.repo.InspectLanding(g.branch, g.changePrefix, g.changeCopy, mode, g.closed)
}

// Stash saves the given paths so a landing can proceed.
func (g *GitRepo) Stash(message string, paths []string) error {
	return g.repo.StashPaths(message, paths)
}

// Unstash restores the most recent stash entry.
func (g *GitRepo) Unstash() error {
	return g.repo.StashPop()
}

// BackUp moves blockers into the run's main-backup folder and puts tracked
// files back to HEAD so the landing sees a clean path. It prunes an
// auto-closed change folder from the main tree.
func (g *GitRepo) BackUp(blockers []gitx.LandBlocker) (string, error) {
	backupDir := filepath.Join(g.dir, ".good-vibes", "runs", g.run.ID, "main-backup")
	if len(blockers) > 0 {
		root, err := g.repo.Root()
		if err != nil {
			return "", err
		}
		for _, blocker := range blockers {
			src := filepath.Join(root, filepath.FromSlash(blocker.Path))
			dst := filepath.Join(backupDir, filepath.FromSlash(blocker.Path))
			if err := moveFile(src, dst); err != nil {
				return "", fmt.Errorf("back up %s: %w", blocker.Path, err)
			}
			if !blocker.Untracked {
				if err := g.repo.RestorePath(blocker.Path); err != nil {
					return "", err
				}
			}
		}
	}
	if g.closed {
		if root, err := g.repo.Root(); err == nil {
			pruneEmptyDirs(filepath.Join(root, filepath.FromSlash(g.changePrefix)))
		}
	}
	if len(blockers) == 0 {
		return "", nil
	}
	return backupDir, nil
}

// Merge merges branch and returns the conflicting paths.
func (g *GitRepo) Merge(branch string) ([]string, error) {
	return g.repo.MergeBranch(branch)
}

// FastForward moves the checkout to branch when it can.
func (g *GitRepo) FastForward(branch string) (bool, error) {
	return g.repo.FastForward(branch)
}

// Switch checks branch out.
func (g *GitRepo) Switch(branch string) error {
	return g.repo.Checkout(branch)
}

// Head returns the current commit.
func (g *GitRepo) Head() (string, error) {
	return g.repo.Head()
}

// CurrentBranch returns the checked-out branch.
func (g *GitRepo) CurrentBranch() (string, error) {
	return g.repo.CurrentBranch()
}

// Push pushes branch to remote.
func (g *GitRepo) Push(remote, branch string) error {
	return g.repo.PushBranch(remote, branch, "")
}

// Replay writes the run's checkpoints to its branch and saves the grouping and
// head it wrote.
func (g *GitRepo) Replay(opts orchestrate.MaterializeOptions) (orchestrate.Materialized, error) {
	return orchestrate.NewStore(g.dir).Materialize(g.repo, g.run, opts)
}

// moveFile moves src to dst, making dst's folders first.
func moveFile(src, dst string) error {
	if err := fsx.MkdirAll(filepath.Dir(dst)); err != nil {
		return err
	}
	if err := os.Remove(dst); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Rename(src, dst)
}

// pruneEmptyDirs removes empty directories inside dir bottom-up, including dir
// itself when empty.
func pruneEmptyDirs(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			pruneEmptyDirs(filepath.Join(dir, entry.Name()))
		}
	}
	_ = os.Remove(dir)
}
