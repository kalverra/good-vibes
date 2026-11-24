package orchestrate

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/docs"
)

// autoClose folds a written close-out into its decision ADR, refreshes any
// existing docs indexes, deletes changes/<slug>/, records a close checkpoint,
// materializes real commits when configured, and rewrites the run-folder
// summary. Failures are soft: the worktree resets to preTree and the run still
// finishes Done so manual `good-vibes done` remains possible.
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

	decisionsDir, _ := cfg.DecisionsDir(worktreeDir)

	preTree, err := r.worktree.Tree()
	if err != nil {
		return fmt.Errorf("auto-close pre-tree: %w", err)
	}

	docsTree := docs.NewTree(worktreeDir, cfg.Docs)
	scan, err := docsTree.Scan()
	if err != nil {
		return r.failAutoClose(state, todo, handoffs, err)
	}

	changedPaths, err := r.worktree.ChangedSince(r.run.Base)
	if err != nil {
		changedPaths = nil
	}
	ch, err := l.changes.Get(r.opts.Slug)
	if err != nil {
		ch = nil
	}
	provenance := change.BuildDoneProvenance(
		relSlash(worktreeDir, cfg.ChangesDir(worktreeDir)),
		relSlash(worktreeDir, cfg.DocsDir(worktreeDir)),
		r.opts.Slug,
		scan,
		changedPaths,
		ch,
	)

	adrFullPath := change.ADRPath(decisionsDir, r.opts.Slug)
	adrRelPath := relSlash(worktreeDir, adrFullPath)
	if err := autoCloseDocIDClash(scan, adrFullPath, r.opts.Slug); err != nil {
		return r.failAutoClose(state, todo, handoffs, err)
	}
	plan, err := l.changes.PlanDone(r.opts.Slug, change.DoneOptions{
		ADRPath:    adrFullPath,
		Provenance: provenance,
	})
	if err != nil {
		return r.failAutoClose(state, todo, handoffs, err)
	}

	if _, err := plan.Apply(); err != nil {
		return r.rollbackAutoClose(preTree, state, todo, handoffs, err)
	}

	if err := r.refreshDocsIndexes(docsTree, cfg.Docs.Nav); err != nil {
		return r.rollbackAutoClose(preTree, state, todo, handoffs, err)
	}

	msg := fmt.Sprintf("Close %s into ADR", r.opts.Slug)
	ref := fmt.Sprintf("refs/good-vibes/%s/close", r.opts.Slug)
	snapshot, err := r.worktree.Snapshot(ref, msg)
	if err != nil {
		return r.rollbackAutoClose(preTree, state, todo, handoffs, fmt.Errorf("checkpoint close: %w", err))
	}

	phase, phaseName := closeCheckpointPhase(r.run, todo)
	changeRel := relSlash(worktreeDir, l.changes.Dir(r.opts.Slug))
	prevCheckpoints := len(r.run.Checkpoints)
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:          "close",
		Ref:           snapshot.Ref,
		Commit:        snapshot.Commit,
		Tree:          snapshot.Tree,
		Phase:         phase,
		PhaseName:     phaseName,
		Close:         true,
		Message:       msg,
		CommitSubject: msg,
		CommitBody:    closing.CloseCommitBody(adrRelPath, changeRel),
		At:            r.opts.Now().UTC().Format(time.RFC3339),
	})
	if err := r.materialize(); err != nil {
		r.run.Checkpoints = r.run.Checkpoints[:prevCheckpoints]
		return r.rollbackAutoClose(preTree, state, todo, handoffs, err)
	}

	done, total := 0, 0
	if todo != nil {
		done, total = todo.Counts()
	}
	state.Done(adrRelPath, done, total)
	if err := r.save(); err != nil {
		return err
	}
	if err := r.rewriteRunFolderSummary(todo, handoffs); err != nil {
		return err
	}
	r.report("auto-close: wrote %s", adrRelPath)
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

// failAutoClose records a failed close outcome before any worktree mutation.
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

// rollbackAutoClose restores the worktree to preTree after a post-apply error
// so changes/<slug>/ stays intact for manual `good-vibes done`.
func (r *runner) rollbackAutoClose(
	preTree string,
	state *closing.State,
	todo *change.Todo,
	handoffs map[int]string,
	err error,
) error {
	// Stage any newly created files (such as the partial ADR or index files) so
	// ResetToTree removes them instead of leaving untracked files behind.
	if _, treeErr := r.worktree.Tree(); treeErr != nil {
		return fmt.Errorf("auto-close rollback stage: %w (after: %w)", treeErr, err)
	}
	if resetErr := r.worktree.ResetToTree(preTree); resetErr != nil {
		return fmt.Errorf("auto-close rollback: %w (after: %w)", resetErr, err)
	}
	return r.failAutoClose(state, todo, handoffs, err)
}

// refreshDocsIndexes updates docs/llms.txt, type maps, and nav.json only when
// the repository already maintains them, matching docs.Tree.StaleIndexes.
func (r *runner) refreshDocsIndexes(docsTree *docs.Tree, navPath string) error {
	_, statErr := os.Stat(filepath.Join(docsTree.Root, docs.IndexFile))
	if statErr != nil && !errors.Is(statErr, fs.ErrNotExist) {
		return fmt.Errorf("stat docs index: %w", statErr)
	}
	hasIndex := statErr == nil
	if !hasIndex && navPath == "" {
		return nil
	}
	projectName := filepath.Base(r.opts.ProjectDir)
	_, err := docsTree.WriteIndex(projectName, navPath)
	return err
}

func autoCloseDocIDClash(scan docs.Scan, adrPath, slug string) error {
	id := change.ADRID(slug)
	for _, doc := range scan.Docs {
		if doc.Meta.ID == id && doc.Path != adrPath {
			return fmt.Errorf("doc id %q is already used by %s; rename that doc's id", id, doc.Rel)
		}
	}
	return nil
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

func relSlash(base, target string) string {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return ""
	}
	return path.Clean(filepath.ToSlash(rel))
}
