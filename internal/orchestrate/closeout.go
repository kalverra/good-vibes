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

// CloseoutLine renders a run's draft close-out for the run summary and status.
// It is empty when the run does not draft: the config turned it off, or the run
// predates the field.
func CloseoutLine(run *Run) string {
	if run == nil || run.Closeout == nil {
		return ""
	}
	switch run.Closeout.Status {
	case CloseoutDrafted:
		return "drafted"
	case CloseoutFailed:
		reason := strings.TrimSpace(run.Closeout.Reason)
		if reason == "" {
			return "not drafted"
		}
		return fmt.Sprintf("not drafted (%s)", reason)
	default:
		return "pending"
	}
}

// resolveCloseout saves the draft turn's worker at run start, so a resume keeps
// the same agent. A resume leaves the saved state alone; a run saved before the
// field existed never drafts.
func (r *runner) resolveCloseout(resume bool) error {
	if resume || !r.opts.Config.Implement.Closeout.Enabled {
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
// the file into the last checkpoint so it lands with the branch.
//
// The step is safe to leave and resume. A nil or finished state writes nothing,
// so a resume never drafts twice. A bad draft is prose trouble, not a run
// failure: a turn error, a timeout, a missing file, or a file that is still
// invalid after one repair turn marks the state failed with a reason and lets
// the run finish. A blocked turn still stops, because it waits on a person.
func (r *runner) draftCloseout(ctx context.Context) error {
	state := r.run.Closeout
	if state == nil || state.Status == CloseoutDrafted || state.Status == CloseoutFailed {
		return nil
	}
	l := r.lane()
	path := filepath.Join(l.changes.Dir(r.opts.Slug), change.CloseoutFile)
	// A blocked turn a resume continues keeps the file it was already writing.
	resuming := l.resumePending("worker")
	// A close-out without the draft marker is a person's work. Keep it.
	if content, err := os.ReadFile(path); err == nil { //nolint:gosec // path is inside the run worktree's change folder
		if !change.CloseoutIsDraft(content) {
			state.Status = CloseoutDrafted
			return r.save()
		}
		// A leftover draft from an earlier run is replaced.
		if !resuming {
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("remove the old close-out draft: %w", err)
			}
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

	result, err := r.closeoutAttempt(ctx, preTree, design.Body, path, prompt, "worker-closeout-a1.log")
	if err != nil {
		return err
	}
	if result.problems != nil {
		// One repair turn in the same session. A missing or empty section is a
		// prompt problem, which one more turn usually fixes.
		r.report("close-out: %v; asking for one repair", result.problems)
		result, err = r.closeoutAttempt(
			ctx,
			preTree,
			design.Body,
			path,
			closeoutRepairPrompt(path, result.problems),
			"worker-closeout-a2.log",
		)
		if err != nil {
			return err
		}
	}
	if reason := result.reason(); reason != nil {
		// Drop whatever the draft turns wrote, so "not drafted" is literally
		// true and nothing half-written reaches the branch.
		if err := r.resetCloseoutTree(preTree); err != nil {
			return err
		}
		state.Status = CloseoutFailed
		state.Reason = reason.Error()
		r.report("warning: close-out not drafted: %v", reason)
		return r.save()
	}
	if err := r.foldSummary(); err != nil {
		return err
	}
	state.Status = CloseoutDrafted
	return r.save()
}

// closeoutResult is one draft turn's outcome. problems are sections a repair
// turn can fix; failure is a draft that turn cannot save, such as a harness
// error, a timeout, or no file at all.
type closeoutResult struct {
	problems error
	failure  error
}

// reason is what keeps the draft from landing, or nil when the file is ready.
func (c closeoutResult) reason() error {
	if c.failure != nil {
		return c.failure
	}
	return c.problems
}

// closeoutAttempt runs one draft turn and reports what is wrong with the file
// it wrote. err is a stop or a broken worktree that must end the run.
func (r *runner) closeoutAttempt(
	ctx context.Context,
	preTree, designBody, path, prompt, logName string,
) (closeoutResult, error) {
	l := r.lane()
	state := r.run.Closeout
	l.beginTask()
	turnErr := l.draftTurn(ctx, prompt, logName, designBody)
	// Close the window before anything else, so a stop path still keeps the
	// turn's spend in the run's rollup.
	state.Usage = state.Usage.Add(l.closeWindow())
	if turnErr != nil {
		if errors.Is(turnErr, ErrStopped) {
			if saveErr := r.save(); saveErr != nil {
				r.report("warning: save the close-out turn's spend: %v", saveErr)
			}
			return closeoutResult{}, turnErr
		}
		return closeoutResult{failure: fmt.Errorf("the draft turn failed: %w", turnErr)}, nil
	}

	content, readErr := os.ReadFile(path) //nolint:gosec // path is inside the run worktree's change folder
	if readErr != nil {
		return closeoutResult{
			failure: fmt.Errorf("the draft turn wrote no %s: %w", change.CloseoutFile, readErr),
		}, nil
	}
	if err := r.guardCloseoutTree(preTree, path, content); err != nil {
		return closeoutResult{}, err
	}
	closeout := &change.Closeout{Path: path, Body: string(content)}
	if _, problems := closeout.Sections(); problems != nil {
		return closeoutResult{problems: problems}, nil //nolint:nilerr // a draft problem is a result, not a run error
	}
	return closeoutResult{}, nil
}

// closeoutRepairPrompt asks for the draft again in the same session, naming
// every problem at once.
func closeoutRepairPrompt(path string, problems error) string {
	text := strings.TrimPrefix(problems.Error(), path+": ")
	return fmt.Sprintf(`The close-out draft at %s is not ready: %s

Rewrite that file in this same session. Keep the "draft: true" front matter and the "# Close-out" title, and give
every section the contract names real content, or "None." when nothing applies. Write only %s.
`, path, text, path)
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

// resetCloseoutTree drops every edit a failed draft turn made, including a
// partial draft, so nothing half-written reaches the branch.
func (r *runner) resetCloseoutTree(preTree string) error {
	l := r.lane()
	postTree, err := l.worktree.Tree()
	if err != nil {
		return err
	}
	if postTree == preTree {
		return nil
	}
	if err := l.worktree.ResetToTree(preTree); err != nil {
		return fmt.Errorf("reset the worktree after the close-out draft: %w", err)
	}
	r.report("warning: the failed close-out draft changed the worktree; reset it")
	return nil
}

// draftTurn runs one close-out turn. Unlike a worker turn, a harness error
// comes back to the caller instead of stopping the run: the code is approved by
// this point, so a bad draft has a manual fallback and must not cost the run its
// done status. A blocked turn still stops, because it waits on a person.
func (l *lane) draftTurn(ctx context.Context, prompt, logName, designBefore string) error {
	l.observe(EventWorkerStarted, func(event *Event) {
		event.Agent = 0
		event.AgentRole = l.lineup().Worker
		event.State = AgentWorking
		event.Detail = "close-out draft"
	})
	if err := l.runDraft(ctx, prompt, logName); err != nil {
		return err
	}
	l.observe(EventWorkerDone, func(event *Event) {
		event.Agent = 0
		event.AgentRole = l.lineup().Worker
		event.State = AgentPassed
	})
	return l.afterTurn(designBefore)
}

// runDraft is runWorker without its stop on a harness error. It keeps the
// session under the worker key, so the repair turn continues the same
// conversation.
func (l *lane) runDraft(ctx context.Context, prompt, logName string) error {
	role := l.lineup().Worker
	req := harness.Request{
		Dir:           l.worktree.Dir,
		Prompt:        prompt,
		Mode:          harness.Batch,
		Model:         modelFor(l.r.opts.Config, role),
		Session:       l.cur().Sessions["worker"],
		Permissions:   l.workerPermissions(),
		Role:          "worker",
		Step:          harness.Step{Kind: StepCloseout},
		ResumePending: l.resumePending("worker"),
	}
	l.observeSession(0, role, l.cur().Sessions["worker"])
	result, err := l.callHarness(ctx, turn{
		adapter: l.workerAdapter(),
		req:     req,
		role:    "worker",
		spec:    role,
		agent:   0,
		logName: logName,
		stream:  true,
	})
	if err != nil {
		// A canceled run is a person's call, not a draft problem.
		if ctx.Err() != nil {
			return l.stopContext(ctx)
		}
		return err
	}
	if result.Blocked {
		return l.stopBlocked("worker", result.Agent, result.Prompted)
	}
	if err := l.clearPending("worker"); err != nil {
		return err
	}
	if result.Session != "" {
		l.cur().Sessions["worker"] = result.Session
		l.observeSession(0, role, result.Session)
	}
	return nil
}
