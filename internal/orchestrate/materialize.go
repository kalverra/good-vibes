package orchestrate

import (
	"errors"
	"fmt"
	"os"

	"github.com/kalverra/good-vibes/internal/gitx"
)

// MaterializeOptions says how a run's checkpoints become commits.
type MaterializeOptions struct {
	// Per is the grouping: PerTask, PerPhase, or PerSquash.
	// "" keeps Run.CommitPer, then PerTask.
	Per string
	// Sign signs every commit.
	Sign bool
	// RemoveWorktree removes Run.Worktree before the replay. It refuses
	// when the worktree holds edits the last checkpoint does not.
	// Store.Materialize only.
	RemoveWorktree bool
}

// Materialized is what the replay wrote.
type Materialized struct {
	Head    string // new branch tip, also saved as Run.BranchHead
	Per     string // grouping used, also saved as Run.CommitPer
	Commits int    // number of commits on top of Run.Base
}

// Replayer writes commits to a branch. *gitx.Repo and *gitx.Worktree satisfy it.
type Replayer interface {
	Replay(branch, base string, plans []gitx.CommitPlan, sign bool) (string, error)
}

// ChangeReader lists the paths that differ between two trees. *gitx.Repo and
// *gitx.Worktree satisfy it. A replayer without it replays untyped commits.
type ChangeReader interface {
	ChangedPaths(from, to string) ([]string, error)
}

// Materialize replays run's checkpoints onto run.Branch from run.Base and sets
// Run.CommitPer and Run.BranchHead. It never saves or touches a worktree.
func Materialize(repo Replayer, run *Run, opts MaterializeOptions) (Materialized, error) {
	if repo == nil {
		return Materialized{}, errors.New("materialize run: nil repo")
	}
	if run == nil {
		return Materialized{}, errors.New("materialize run: nil run")
	}
	per := opts.Per
	if per == "" {
		per = run.CommitPer
	}
	if per == "" {
		per = PerTask
	}
	var changed ChangedPaths
	if reader, ok := repo.(ChangeReader); ok {
		changed = reader.ChangedPaths
	}
	plans, err := CommitPlans(run, per, changed)
	if err != nil {
		return Materialized{}, err
	}
	head, err := repo.Replay(run.Branch, run.Base, plans, opts.Sign)
	if err != nil {
		return Materialized{}, err
	}
	run.CommitPer = per
	run.BranchHead = head
	return Materialized{Head: head, Per: per, Commits: len(plans)}, nil
}

// Materialize guards and removes the worktree when asked, calls Materialize,
// and saves run. On any error the run record is not saved.
func (s *Store) Materialize(repo *gitx.Repo, run *Run, opts MaterializeOptions) (Materialized, error) {
	if repo == nil {
		return Materialized{}, errors.New("materialize run: nil repo")
	}
	if run == nil {
		return Materialized{}, errors.New("materialize run: nil run")
	}
	if opts.RemoveWorktree {
		if err := removeWorktreeForReplay(repo, run); err != nil {
			return Materialized{}, err
		}
	}
	result, err := Materialize(repo, run, opts)
	if err != nil {
		return Materialized{}, err
	}
	if err := s.Save(run); err != nil {
		return Materialized{}, err
	}
	return result, nil
}

// removeWorktreeForReplay removes a run's linked worktree before its branch is
// replayed. It refuses when the worktree holds edits the last checkpoint does
// not, so manual work is never discarded.
func removeWorktreeForReplay(repo *gitx.Repo, run *Run) error {
	if run.Worktree == "" {
		return nil
	}
	info, err := os.Stat(run.Worktree)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("check worktree %s: %w", run.Worktree, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("worktree %s is not a directory", run.Worktree)
	}
	if len(run.Checkpoints) == 0 {
		return fmt.Errorf("run %s has no checkpoints", run.ID)
	}
	last := run.Checkpoints[len(run.Checkpoints)-1]
	current, err := (&gitx.Worktree{Dir: run.Worktree}).Tree()
	if err != nil {
		return fmt.Errorf("read worktree %s: %w", run.Worktree, err)
	}
	if last.Tree != "" && current != last.Tree {
		return fmt.Errorf(
			"worktree %s has changes the run did not checkpoint; commit or discard them before replaying",
			run.Worktree,
		)
	}
	return repo.RemoveWorktree(run.Worktree)
}
