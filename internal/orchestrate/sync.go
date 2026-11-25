package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// RebaseOutcome is what a checkpoint rebase produced. Empty Conflicts means
// every checkpoint kept its own tree and Checkpoints holds the rebased copies.
type RebaseOutcome struct {
	// Checkpoints are the rebased copies, in run order, up to the first
	// conflict. It is empty when the first checkpoint conflicts.
	Checkpoints []Checkpoint
	// Folded names the checkpoints from the first conflict onward. They fold
	// into the sync checkpoint an integration round saves.
	Folded []string
	// Conflicts lists the paths the first folded checkpoint conflicted in.
	Conflicts []string
}

// RebaseCheckpoints merges every checkpoint tree onto target with old as the
// merge base. A checkpoint tree is a full snapshot on old, so replaying it onto
// a newer parent would revert the base's changes; a three-way merge keeps both
// sides. Clean checkpoints get new hidden refs, chained from target, and the
// old refs stay available for inspection until the run closes.
//
// A conflict is an outcome: the checkpoints before it come back rebased in
// memory and no ref is moved, so a resume can repeat the sync from the same
// state.
func (s *Store) RebaseCheckpoints(
	repo *gitx.Repo,
	run *Run,
	old, target string,
) (RebaseOutcome, error) {
	if repo == nil {
		return RebaseOutcome{}, errors.New("rebase checkpoints: nil repo")
	}
	if run == nil {
		return RebaseOutcome{}, errors.New("rebase checkpoints: nil run")
	}
	if strings.TrimSpace(old) == "" {
		return RebaseOutcome{}, errors.New("rebase checkpoints: old base is required")
	}
	if strings.TrimSpace(target) == "" {
		return RebaseOutcome{}, errors.New("rebase checkpoints: target is required")
	}

	rebased := make([]Checkpoint, 0, len(run.Checkpoints))
	var folded []string
	var conflicts []string
	for _, checkpoint := range run.Checkpoints {
		if len(conflicts) > 0 {
			folded = append(folded, checkpoint.Name)
			continue
		}
		merged, err := repo.MergeTrees(old, target, checkpoint.Tree)
		if err != nil {
			return RebaseOutcome{}, err
		}
		if len(merged.Conflicts) > 0 {
			conflicts = merged.Conflicts
			folded = append(folded, checkpoint.Name)
			continue
		}
		rebasedCheckpoint := checkpoint
		rebasedCheckpoint.Tree = merged.Tree
		rebased = append(rebased, rebasedCheckpoint)
	}
	if len(folded) > 0 {
		return RebaseOutcome{Checkpoints: rebased, Folded: folded, Conflicts: conflicts}, nil
	}

	parent := target
	for i := range rebased {
		commit, err := repo.CommitTree(rebased[i].Tree, parent, rebased[i].Message)
		if err != nil {
			return RebaseOutcome{}, err
		}
		// Keep the old ref, so a person can inspect it after a sync, and write
		// the rebased tree under a ref named for the new base.
		ref := rebased[i].Ref + "-" + shortCommit(target)
		if err := repo.UpdateRef(ref, commit); err != nil {
			return RebaseOutcome{}, err
		}
		rebased[i].Ref = ref
		rebased[i].Commit = commit
		parent = commit
	}
	return RebaseOutcome{Checkpoints: rebased}, nil
}

// syncBase moves the run's base to the base branch's tip before the final gate.
// The checkpoint trees are rebased so a real-commit replay stays linear and no
// base change is reverted. A base that has not moved costs one ancestor check.
func (r *runner) syncBase(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return r.runRecorder().Stop(stopReason(ctx))
	}
	if r.repo == nil || r.worktree == nil {
		return nil
	}
	target, ok, err := r.syncTarget()
	if err != nil {
		return err
	}
	if !ok {
		return nil
	}
	old := r.run.Base
	if target == old {
		return nil
	}
	ancestor, err := r.repo.IsAncestor(target, old)
	if err != nil {
		return fmt.Errorf("compare the base branch with the run base: %w", err)
	}
	if ancestor {
		return nil
	}

	workTree, err := r.worktree.Tree()
	if err != nil {
		return fmt.Errorf("read the run tree before syncing: %w", err)
	}
	merged, err := r.repo.MergeTrees(old, workTree, target)
	if err != nil {
		return err
	}
	outcome, err := r.runs.RebaseCheckpoints(r.repo, r.run, old, target)
	if err != nil {
		return err
	}
	if len(merged.Conflicts) > 0 || len(outcome.Conflicts) > 0 {
		return r.stopSyncConflict(old, target, merged, outcome)
	}
	if len(outcome.Folded) > 0 {
		return r.runRecorder().Stop(fmt.Sprintf(
			"base sync folds %d checkpoint(s) but the run tree merged cleanly; resume the sync",
			len(outcome.Folded),
		))
	}

	if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return fmt.Errorf("write the synced tree: %w", err)
	}
	r.run.Checkpoints = outcome.Checkpoints
	r.run.Base = target
	r.run.Sync = &SyncState{
		From: old,
		To:   target,
		At:   r.opts.Now().UTC().Format(time.RFC3339),
	}
	if err := r.materialize(); err != nil {
		return err
	}
	if err := r.save(); err != nil {
		return err
	}
	r.report(
		"base synced: %s %s → %s",
		r.run.BaseBranch,
		shortCommit(old),
		shortCommit(target),
	)
	return nil
}

// stopSyncConflict writes the conflicted tree into the run worktree and saves
// the sync's folded checkpoints, then stops so a person can resume into the
// integration round that resolves it.
func (r *runner) stopSyncConflict(
	old, target string,
	merged gitx.MergeResult,
	outcome RebaseOutcome,
) error {
	if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return fmt.Errorf("write the conflicted base tree: %w", err)
	}
	r.run.Sync = &SyncState{
		From:   old,
		To:     target,
		At:     r.opts.Now().UTC().Format(time.RFC3339),
		Folded: outcome.Folded,
	}
	if err := r.save(); err != nil {
		return err
	}
	conflicts := merged.Conflicts
	if len(conflicts) == 0 {
		conflicts = outcome.Conflicts
	}
	files := strings.Join(conflicts, ", ")
	if files == "" {
		files = "unknown files"
	}
	r.report("warning: base sync conflicts with %s in %s", r.run.BaseBranch, files)
	return r.runRecorder().Stop(fmt.Sprintf(
		"base sync conflicts with %s in %s",
		r.run.BaseBranch,
		files,
	))
}

// syncTarget returns the commit the run should sync onto. It is the base
// branch's local tip, or its remote-tracking tip after a successful fetch when
// the ship recipe opens a pull request. A failed fetch warns and keeps the local
// ref. The second result is false when there is nothing to sync.
func (r *runner) syncTarget() (string, bool, error) {
	base := strings.TrimSpace(r.run.BaseBranch)
	if base == "" {
		r.report("warning: no base branch is checked out; skipping the base sync")
		return "", false, nil
	}
	ref := "refs/heads/" + base
	if slices.Contains(r.policy.Ship, config.ShipPR) {
		remote := shipRemote(r.opts.Config.Publish)
		fetched, err := r.repo.Fetch(remote, base)
		if err != nil {
			r.report("warning: fetch %s/%s for the base sync: %v", remote, base, err)
		} else {
			ref = fetched
		}
	}
	target, ok, err := r.repo.RefHash(ref)
	if err != nil {
		return "", false, fmt.Errorf("read base branch %s: %w", base, err)
	}
	if !ok {
		r.report("warning: base branch %s does not exist; skipping the base sync", base)
		return "", false, nil
	}
	return target, true, nil
}
