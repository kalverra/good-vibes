package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// closeoutPrompt is the context for the draft close-out turn.
type closeoutPrompt struct {
	Slug       string
	Proposal   string
	Design     string
	Handoffs   string
	Intent     string
	Good       []string
	OutputPath string
	Guide      string
}

// GoodList is one bullet per pattern the final reviewers asked the worker to
// keep.
func (p closeoutPrompt) GoodList() string {
	lines := make([]string, 0, len(p.Good))
	for _, good := range p.Good {
		lines = append(lines, "- "+good)
	}
	return strings.Join(lines, "\n")
}

// resolveCloseout saves the draft turn's worker at run start, so a resume keeps
// the same agent. A resume leaves the saved state alone; a run saved before the
// field existed never drafts.
func (r *runner) resolveCloseout(resume bool) error {
	if resume || !r.opts.Config.Implement.Closeout.Draft {
		return nil
	}
	worker, err := closeoutWorker(r.opts.Config, r.run.Final, r.lane().lineup().Worker)
	if err != nil {
		return err
	}
	r.run.Closeout = &CloseoutState{Worker: worker, Status: CloseoutPending}
	return nil
}

// closeoutWorker reads the configured close-out role. An empty value inherits
// the final gate's worker, then the last phase's worker when the run has no
// final gate.
func closeoutWorker(cfg config.Config, final *FinalLineup, last Role) (Role, error) {
	raw := strings.TrimSpace(cfg.Implement.Closeout.Worker)
	if raw == "" {
		if final != nil && final.Worker.Harness != "" {
			return final.Worker, nil
		}
		if last.Harness == "" {
			return Role{}, errors.New("implement.closeout.worker has no harness to inherit")
		}
		return last, nil
	}
	worker, err := ParseRole(raw, cfg.DefaultHarness, KnownHarnesses(cfg))
	if err != nil {
		return Role{}, fmt.Errorf("implement.closeout.worker: %w", err)
	}
	return worker, nil
}

// draftCloseout writes the draft close-out after the final gate approves. It
// runs before the summary so the summary's totals include its spend, and folds
// the file into the last checkpoint so it lands with the branch. A nil or
// finished state writes nothing, which keeps a resume idempotent.
func (r *runner) draftCloseout(ctx context.Context) error {
	state := r.run.Closeout
	if state == nil || state.Status == CloseoutDrafted || state.Status == CloseoutFailed {
		return nil
	}
	l := r.lane()
	path := filepath.Join(l.changes.Dir(r.opts.Slug), change.CloseoutFile)
	// A close-out without the draft marker is a person's work. Keep it.
	if content, err := os.ReadFile(path); err == nil { //nolint:gosec // path is inside the run worktree's change folder
		if !change.CloseoutIsDraft(content) {
			state.Status = CloseoutDrafted
			return r.save()
		}
		// A leftover draft from an earlier run is replaced.
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("remove the old close-out draft: %w", err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("read the old close-out draft: %w", err)
	}

	todo, design, err := l.loadTodo()
	if err != nil {
		return err
	}
	prompt, err := r.closeoutPrompt(todo, design, path)
	if err != nil {
		return err
	}
	if err := r.useCloseoutLineup(state.Worker); err != nil {
		return err
	}
	preTree, err := l.worktree.Tree()
	if err != nil {
		return err
	}
	r.report("close-out: drafting %s", change.CloseoutFile)
	l.progress()
	l.beginTask()
	workerErr := l.workerAttempt(
		ctx,
		prompt,
		"worker-closeout-a1.log",
		"close-out draft",
		design.Body,
		harness.Step{Kind: StepCloseout},
	)
	state.Usage = state.Usage.Add(l.closeWindow())
	if workerErr != nil {
		return workerErr
	}

	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run worktree's change folder
	if err != nil {
		return fmt.Errorf("the close-out draft wrote no %s: %w", change.CloseoutFile, err)
	}
	if err := r.guardCloseoutTree(preTree, path, content); err != nil {
		return err
	}
	closeout := &change.Closeout{Path: path, Body: string(content)}
	if _, err := closeout.Sections(); err != nil {
		return err
	}
	if err := r.foldSummary(); err != nil {
		return err
	}
	state.Status = CloseoutDrafted
	return r.save()
}

// closeoutPrompt builds the draft turn's prompt from what the run already
// wrote: the proposal, the trimmed design, every phase handoff, and the final
// reviewers' notes.
func (r *runner) closeoutPrompt(todo *change.Todo, design *change.Design, path string) (string, error) {
	l := r.lane()
	intent := ""
	var good []string
	if r.run.Gate != nil {
		intent, good = finalReviewContext(r.run.Gate.Verdicts)
	}
	return renderPrompt(r.prompts.closeout, closeoutPrompt{
		Slug:       r.opts.Slug,
		Proposal:   l.readProposal(),
		Design:     change.TrimDesign(design.Body),
		Handoffs:   l.closeoutHandoffs(todo),
		Intent:     intent,
		Good:       good,
		OutputPath: path,
		Guide:      change.CloseoutGuide,
	})
}

// closeoutHandoffs joins every phase handoff the run wrote, in design order.
func (l *lane) closeoutHandoffs(todo *change.Todo) string {
	var parts []string
	bodies := l.handoffBodies(todo)
	for _, phase := range todo.Phases {
		body := strings.TrimSpace(bodies[phase.Number])
		if body == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf(
			"### Phase %d: %s\n\n%s",
			phase.Number,
			displayPhaseName(phase),
			body,
		))
	}
	return strings.Join(parts, "\n\n")
}

// useCloseoutLineup switches the lane to the one-worker close-out lineup. The
// turn starts its own conversation, so it does not inherit the last phase's or
// the final gate's session. A blocked turn that a resume continues keeps its
// session.
func (r *runner) useCloseoutLineup(worker Role) error {
	roles := Roles{Worker: worker, MaxRounds: 1}
	if err := r.useFinalLineup(roles); err != nil {
		return err
	}
	if !r.lane().resumePending("worker") {
		r.lane().clearRoleSessions()
	}
	return nil
}

// guardCloseoutTree undoes anything the draft turn wrote outside its own file.
// The turn may write anything, so the binary keeps the close-out and resets
// every other path to the tree it snapshotted before the turn.
func (r *runner) guardCloseoutTree(preTree, path string, content []byte) error {
	l := r.lane()
	postTree, err := l.worktree.Tree()
	if err != nil {
		return err
	}
	if postTree == preTree {
		return nil
	}
	closeoutRel, err := filepath.Rel(l.worktree.Dir, path)
	if err != nil {
		return fmt.Errorf("locate the close-out draft in the worktree: %w", err)
	}
	changed, err := l.worktree.ChangedBetweenTrees(preTree, postTree)
	if err != nil {
		return fmt.Errorf("read the close-out draft's changes: %w", err)
	}
	// The draft itself is the only write a good turn makes.
	onlyDraft := len(changed) > 0
	for _, rel := range changed {
		if filepath.ToSlash(filepath.Clean(rel)) != filepath.ToSlash(closeoutRel) {
			onlyDraft = false
			break
		}
	}
	if onlyDraft {
		return nil
	}
	if err := l.worktree.ResetToTree(preTree); err != nil {
		return fmt.Errorf("reset the worktree after the close-out draft: %w", err)
	}
	if err := fsx.WriteFile(path, content); err != nil {
		return fmt.Errorf("restore the close-out draft: %w", err)
	}
	r.report("warning: the close-out draft changed other files; kept only %s", change.CloseoutFile)
	return nil
}
