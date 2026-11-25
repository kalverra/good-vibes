package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// syncCheckpointName is the checkpoint a conflicting base sync folds into.
const syncCheckpointName = "sync"

// syncNoteKey names the base sync's worker logs and commit note.
const syncNoteKey = "base-sync"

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

	written, err := s.writeRebasedCheckpoints(repo, target, rebased)
	if err != nil {
		return RebaseOutcome{}, err
	}
	return RebaseOutcome{Checkpoints: written}, nil
}

// writeRebasedCheckpoints chains checkpoints from target under new hidden refs.
// The old refs stay in place, so a person can inspect them after a sync. The
// clean path and a resolved sync's prefix share it.
func (s *Store) writeRebasedCheckpoints(
	repo *gitx.Repo,
	target string,
	checkpoints []Checkpoint,
) ([]Checkpoint, error) {
	rebased := make([]Checkpoint, len(checkpoints))
	copy(rebased, checkpoints)
	parent := target
	for i := range rebased {
		commit, err := repo.CommitTree(rebased[i].Tree, parent, rebased[i].Message)
		if err != nil {
			return nil, err
		}
		ref := rebased[i].Ref + "-" + shortCommit(target)
		if err := repo.UpdateRef(ref, commit); err != nil {
			return nil, err
		}
		rebased[i].Ref = ref
		rebased[i].Commit = commit
		parent = commit
	}
	return rebased, nil
}

// syncBase moves the run's base to the base branch's tip before the final gate.
// The checkpoint trees are rebased so a real-commit replay stays linear and no
// base change is reverted. A base that has not moved costs one ancestor check.
// A conflict goes to an integration round, which saves a sync checkpoint.
func (r *runner) syncBase(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return r.runRecorder().Stop(stopReason(ctx))
	}
	if r.repo == nil || r.worktree == nil {
		return nil
	}
	// A resume after a conflict continues the integration round instead of
	// repeating the merge.
	if sync := r.run.Sync; sync != nil && sync.Problem != nil {
		return r.resolveSyncConflict(ctx)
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
	if len(merged.Conflicts) > 0 {
		return r.beginSyncConflict(ctx, old, target, merged, outcome)
	}
	if len(outcome.Conflicts) > 0 {
		// The run head merged cleanly; only an intermediate checkpoint could
		// not rebase. Fold it into a sync checkpoint without a worker turn.
		if err := r.worktree.ResetToTree(merged.Tree); err != nil {
			return fmt.Errorf("write the synced tree: %w", err)
		}
		return r.finishSync(old, target, outcome, nil, Usage{})
	}

	if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return fmt.Errorf("write the synced tree: %w", err)
	}
	r.run.Checkpoints = outcome.Checkpoints
	r.run.Base = target
	// The sync resolved the last warning by moving the base and merging.
	r.run.Forecast = nil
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

// beginSyncConflict writes the conflicted tree into the run worktree, saves the
// sync as the integration round's problem, and starts that round.
func (r *runner) beginSyncConflict(
	ctx context.Context,
	old, target string,
	merged gitx.MergeResult,
	outcome RebaseOutcome,
) error {
	if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return fmt.Errorf("write the conflicted base tree: %w", err)
	}
	r.run.Sync = &SyncState{
		From:    old,
		To:      target,
		At:      r.opts.Now().UTC().Format(time.RFC3339),
		Folded:  outcome.Folded,
		Problem: &IntegrationProblem{Conflicts: merged.Conflicts},
	}
	if err := r.save(); err != nil {
		return err
	}
	files := strings.Join(merged.Conflicts, ", ")
	if files == "" {
		files = "unknown files"
	}
	r.report("warning: base sync conflicts with %s in %s", r.run.BaseBranch, files)
	return r.resolveSyncConflict(ctx)
}

// resolveSyncConflict runs the integration round that resolves a saved base
// sync conflict, then folds the conflicting checkpoints into a sync checkpoint
// and moves the run base.
func (r *runner) resolveSyncConflict(ctx context.Context) error {
	sync := r.run.Sync
	if sync == nil || sync.Problem == nil {
		return nil
	}
	if err := r.ensureSyncLineup(); err != nil {
		return err
	}
	todo, _, err := r.lane().loadTodo()
	if err != nil {
		return err
	}
	scope, err := r.syncIntegrationScope(todo, sync.From, sync.To, *sync.Problem)
	if err != nil {
		return err
	}
	totals, err := r.integrateTree(ctx, scope)
	if err != nil {
		return err
	}
	outcome, err := r.runs.RebaseCheckpoints(r.repo, r.run, sync.From, sync.To)
	if err != nil {
		return err
	}
	return r.finishSync(sync.From, sync.To, outcome, sync.Problem, totals)
}

// syncIntegrationScope builds the base sync's integration round. It spends the
// final gate's budgets, which the sync clears before verify, and skips review
// because the final reviewers see the synced diff next.
func (r *runner) syncIntegrationScope(
	todo *change.Todo,
	old, target string,
	problem IntegrationProblem,
) (integrationScope, error) {
	if r.run.Gate == nil {
		return integrationScope{}, errors.New("base sync: the final gate is not open")
	}
	l := r.lane()
	last, ok := lastPhaseWithTasks(todo)
	if !ok {
		return integrationScope{}, errors.New("base sync: the design has no phase to file the checkpoint under")
	}
	return integrationScope{
		label:     "the base sync",
		roundsMsg: "resolving the base sync",
		round:     &r.run.Gate.Round,
		budgets:   &r.run.Gate.Budgets,
		maxFails:  r.policy.MaxVerifyFails,
		nextRound: r.run.Gate.nextReviewRound,
		// Verify the run's work against the new base, not the base's own
		// changes. A resolved conflict file still differs from the new base.
		diffBase: target,
		problem:  problem,
		prompt: integrationPrompt{
			Slug: r.opts.Slug,
			Sync: &integrationSync{
				Branch: r.run.BaseBranch,
				From:   shortCommit(old),
				To:     shortCommit(target),
			},
			NotePath: l.integrateNotePath(syncNoteKey),
		},
		handoffs:      func() string { return l.allHandoffs(todo) },
		step:          harness.Step{Kind: StepIntegrate, Phase: last.Number},
		logName:       syncNoteKey,
		review:        false,
		feedbackLabel: "the base sync",
		reviewTask:    change.Task{Text: "Resolve the base sync with " + r.run.BaseBranch},
	}, nil
}

// finishSync writes the rebased prefix, folds every conflicting checkpoint
// into a sync checkpoint, moves the run base, and replays a real-commit run.
func (r *runner) finishSync(
	old, target string,
	outcome RebaseOutcome,
	problem *IntegrationProblem,
	totals Usage,
) error {
	todo, _, err := r.lane().loadTodo()
	if err != nil {
		return err
	}
	rebased, err := r.runs.writeRebasedCheckpoints(r.repo, target, outcome.Checkpoints)
	if err != nil {
		return err
	}
	r.run.Checkpoints = rebased
	if err := r.saveSyncCheckpoint(todo, target, totals); err != nil {
		return err
	}
	r.run.Base = target
	// The sync resolved the last warning by moving the base and merging.
	r.run.Forecast = nil
	r.run.Sync = &SyncState{
		From:     old,
		To:       target,
		At:       r.opts.Now().UTC().Format(time.RFC3339),
		Folded:   outcome.Folded,
		Resolved: syncResolvedFiles(problem, outcome),
	}
	// The sync is its own problem. The final gate starts with a fresh budget.
	r.run.Gate.Round = 0
	r.run.Gate.Budgets = newBudgets()
	r.run.Round = 1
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

// saveSyncCheckpoint records the resolved tree as the `sync` checkpoint, filed
// under the last phase that carries work.
func (r *runner) saveSyncCheckpoint(todo *change.Todo, target string, totals Usage) error {
	last, ok := lastPhaseWithTasks(todo)
	if !ok {
		return errors.New("base sync: the design has no phase to file the checkpoint under")
	}
	l := r.lane()
	commitSubject, commitBody := change.ParseCommitNote(l.readNote(l.integrateNotePath(syncNoteKey)))
	message := fmt.Sprintf("Sync with %s at %s", r.run.BaseBranch, shortCommit(target))
	// A later sync must not overwrite an earlier resolution. The target's short
	// commit keeps each sync checkpoint's ref distinct and inspectable.
	ref := fmt.Sprintf(
		"refs/good-vibes/%s/%s-%s",
		r.opts.Slug,
		syncCheckpointName,
		shortCommit(target),
	)
	snapshot, err := r.worktree.Snapshot(ref, message)
	if err != nil {
		return fmt.Errorf("checkpoint %s: %w", syncCheckpointName, err)
	}
	r.run.Step = ""
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:          syncCheckpointName,
		Ref:           snapshot.Ref,
		Commit:        snapshot.Commit,
		Tree:          snapshot.Tree,
		Phase:         last.Number,
		PhaseName:     last.Name,
		Message:       message,
		CommitSubject: commitSubject,
		CommitBody:    commitBody,
		Usage:         totals,
		At:            r.opts.Now().UTC().Format(time.RFC3339),
	})
	r.report("resolved the base sync (%s)", syncCheckpointName)
	return nil
}

// syncResolvedFiles lists the files the base sync resolved, clean or through
// an integration round.
func syncResolvedFiles(problem *IntegrationProblem, outcome RebaseOutcome) []string {
	seen := map[string]bool{}
	var resolved []string
	add := func(files []string) {
		for _, file := range files {
			if file == "" || seen[file] {
				continue
			}
			seen[file] = true
			resolved = append(resolved, file)
		}
	}
	if problem != nil {
		add(problem.Conflicts)
	}
	add(outcome.Conflicts)
	slices.Sort(resolved)
	return resolved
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
