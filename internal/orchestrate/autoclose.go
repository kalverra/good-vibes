package orchestrate

import (
	"fmt"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
)

// autoClose folds a written close-out into its decision ADR through
// closing.Prepare and closing.Plan.Apply, records the close checkpoint,
// materializes real commits when configured, and rewrites the run-folder
// summary. Apply resets the worktree on failure, so the changes folder stays
// intact for manual `good-vibes done`. Failures are soft: the run still
// finishes Done.
func (r *runner) autoClose() error {
	state := r.run.Close
	if state == nil || state.Status != closing.ClosePending {
		return nil
	}

	l := r.lane()
	todo, _, _ := l.loadTodo()
	handoffs := l.handoffBodies(todo)

	worktreeDir := r.worktree.Dir
	cfg := r.opts.Config
	var closeoutStatus *closing.CloseoutStatus
	if r.run.Closeout != nil {
		closeoutStatus = &r.run.Closeout.Status
	}
	if reason := closing.SkipReason(closeoutStatus, cfg, worktreeDir); reason != "" {
		return r.skipAutoClose(state, todo, handoffs, reason)
	}

	tree := closing.Tree{Dir: worktreeDir, Config: cfg, Worktree: r.worktree}
	plan, err := closing.Prepare(tree, closing.Request{
		Slug: r.opts.Slug,
		// The run itself is closing, so run checks do not apply. Base stays set
		// so provenance reads the run's diff.
		Run: &closing.RunFacts{Base: r.run.Base},
	})
	if err != nil {
		return r.failAutoClose(state, todo, handoffs, err)
	}

	result, err := plan.Apply(func(result closing.Result) error {
		return r.recordClose(result, todo)
	})
	if err != nil {
		return r.failAutoClose(state, todo, handoffs, err)
	}

	done, total := 0, 0
	if todo != nil {
		done, total = todo.Counts()
	}
	state.Done(result.ADRPath, done, total)
	if err := r.save(); err != nil {
		return err
	}
	if err := r.rewriteRunFolderSummary(todo, handoffs); err != nil {
		return err
	}
	r.report("auto-close: wrote %s", result.ADRPath)
	return nil
}

// recordClose snapshots the close checkpoint and materializes real commits. It
// runs inside Plan.Apply, which resets the worktree when it returns an error.
func (r *runner) recordClose(result closing.Result, todo *change.Todo) error {
	ref := fmt.Sprintf("refs/good-vibes/%s/close", r.opts.Slug)
	snapshot, err := r.worktree.Snapshot(ref, result.CommitSubject)
	if err != nil {
		return fmt.Errorf("checkpoint close: %w", err)
	}

	phase, phaseName := closeCheckpointPhase(r.run, todo)
	prevCheckpoints := len(r.run.Checkpoints)
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:          "close",
		Ref:           snapshot.Ref,
		Commit:        snapshot.Commit,
		Tree:          snapshot.Tree,
		Phase:         phase,
		PhaseName:     phaseName,
		Close:         true,
		Message:       result.CommitSubject,
		CommitSubject: result.CommitSubject,
		CommitBody:    result.CommitBody,
		At:            r.opts.Now().UTC().Format(time.RFC3339),
	})
	r.refreshForecast(snapshot.Tree)
	if err := r.materialize(); err != nil {
		r.run.Checkpoints = r.run.Checkpoints[:prevCheckpoints]
		return err
	}
	return nil
}

// skipAutoClose records a skipped close outcome and updates the run-folder
// summary without modifying the worktree.
func (r *runner) skipAutoClose(
	state *closing.State,
	todo *change.Todo,
	handoffs map[int]string,
	reason string,
) error {
	state.Skip(reason)
	if err := r.save(); err != nil {
		return err
	}
	return r.rewriteRunFolderSummary(todo, handoffs)
}

// failAutoClose records a failed close outcome. Apply already reset the
// worktree, so the changes folder stays intact for manual `good-vibes done`.
func (r *runner) failAutoClose(
	state *closing.State,
	todo *change.Todo,
	handoffs map[int]string,
	err error,
) error {
	state.Fail(err)
	r.report("warning: auto-close failed: %v", err)
	if saveErr := r.save(); saveErr != nil {
		return saveErr
	}
	return r.rewriteRunFolderSummary(todo, handoffs)
}

func closeCheckpointPhase(run *Run, todo *change.Todo) (int, string) {
	if last, ok := lastPhaseWithTasks(todo); ok {
		return last.Number, last.Name
	}
	if len(run.Checkpoints) > 0 {
		last := run.Checkpoints[len(run.Checkpoints)-1]
		return last.Phase, last.PhaseName
	}
	return 0, ""
}
