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
	"github.com/kalverra/good-vibes/internal/closing"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/harness"
)

// closeoutPrompt is the context for the close-out turn.
type closeoutPrompt struct {
	Slug       string
	Proposal   string
	Design     string
	Handoffs   string
	Intent     string
	Good       []string
	FollowUps  []GateFinding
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

// FollowUpsList is one bullet per finding the final gate deferred.
func (p closeoutPrompt) FollowUpsList() string {
	lines := make([]string, 0, len(p.FollowUps))
	for _, finding := range p.FollowUps {
		lines = append(lines, "- "+finding.Text)
	}
	return strings.Join(lines, "\n")
}

// resolveCloseout saves the close-out turn's worker at run start, so a resume
// keeps the same agent. A resume leaves the saved state alone; a run saved
// before the field existed never writes a close-out.
func (r *runner) resolveCloseout(resume bool) error {
	if resume || !r.opts.Config.Implement.Closeout.Enabled {
		return nil
	}
	worker, err := closeoutWorker(r.opts.Config, r.run.Final, r.lane().lineup().Worker)
	if err != nil {
		return err
	}
	r.run.Closeout = &CloseoutState{Worker: worker, Status: closing.CloseoutPending}
	if r.opts.Config.Implement.Closeout.AutoClose {
		r.run.Close = &closing.State{Status: closing.ClosePending}
	}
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

// writeCloseout writes the close-out after the final gate approves. It runs
// before the summary so the summary's totals include its spend, and folds the
// file into the last checkpoint so it lands with the branch.
//
// The step is safe to leave and resume. A nil or finished state writes nothing,
// so a resume never writes twice. A bad close-out is prose trouble, not a run
// failure: a turn error, a timeout, a missing file, or a file that is still
// invalid after one repair turn marks the state failed with a reason and lets
// the run finish. A blocked turn still stops, because it waits on a person.
func (r *runner) writeCloseout(ctx context.Context) error {
	state := r.run.Closeout
	if state == nil || state.Status == closing.CloseoutWritten || state.Status == closing.CloseoutFailed {
		return nil
	}
	l := r.lane()
	path := filepath.Join(l.changes.Dir(r.opts.Slug), change.CloseoutFile)
	// A blocked turn a resume continues keeps the file it was already writing.
	resuming := l.resumePending("worker")
	// Keep any pre-existing closeout.md when not resuming.
	if !resuming {
		if _, err := os.Stat(path); err == nil {
			state.Status = closing.CloseoutWritten
			return r.save()
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat existing close-out: %w", err)
		}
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
	r.report("close-out: writing %s", change.CloseoutFile)
	l.progress()

	result, err := r.closeoutAttempt(ctx, path, prompt, "worker-closeout-a1.log")
	if err != nil {
		return err
	}
	// The first turn's tree is where the whole close-out flow started. A
	// failure after two turns resets all the way back to it.
	firstBefore := result.before
	if result.problems != nil {
		// One repair turn in the same session. A missing or empty section is a
		// prompt problem, which one more turn usually fixes.
		r.report("close-out: %v; asking for one repair", result.problems)
		result, err = r.closeoutAttempt(
			ctx,
			path,
			closeoutRepairPrompt(path, result.problems),
			"worker-closeout-a2.log",
		)
		if err != nil {
			return err
		}
	}
	if reason := result.reason(); reason != nil {
		// Drop whatever the close-out turns wrote, so "not written" is literally
		// true and nothing half-written reaches the branch.
		if err := r.resetCloseoutTree(firstBefore); err != nil {
			return err
		}
		state.Status = closing.CloseoutFailed
		state.Reason = reason.Error()
		r.report("warning: close-out not written: %v", reason)
		return r.save()
	}
	if err := r.foldSummary(); err != nil {
		return err
	}
	state.Status = closing.CloseoutWritten
	return r.save()
}

// closeoutResult is one close-out turn's outcome. problems are sections a
// repair turn can fix; failure is a close-out that turn cannot save, such as a
// harness error, a timeout, or no file at all.
type closeoutResult struct {
	problems error
	failure  error
	// before is the worktree tree the turn started from. The flow resets to the
	// first turn's before when a later turn fails, since the two turns share
	// one close-out.
	before string
}

// reason is what keeps the close-out from landing, or nil when the file is
// ready.
func (c closeoutResult) reason() error {
	if c.failure != nil {
		return c.failure
	}
	return c.problems
}

// closeoutAttempt runs one close-out turn and reports what is wrong with the
// file it wrote. err is a stop or a broken worktree that must end the run.
func (r *runner) closeoutAttempt(
	ctx context.Context,
	path, prompt, logName string,
) (closeoutResult, error) {
	l := r.lane()
	state := r.run.Closeout
	l.beginTask()
	turn, turnErr := l.takeTurn(ctx, turnSpec{
		role:       "worker",
		spec:       l.lineup().Worker,
		agent:      0,
		adapter:    l.workerAdapter(),
		prompt:     prompt,
		effort:     roleEffort(l.lineup().Worker, ""),
		step:       harness.Step{Kind: StepCloseout},
		sessionKey: "worker",
		logName:    logName,
		detail:     "close-out",
		stream:     true,
		touch:      mayTouchPath(path),
	})
	out := closeoutResult{before: turn.before}
	// Close the window before anything else, so a stop path still keeps the
	// turn's spend in the run's rollup.
	state.Usage = state.Usage.Add(l.closeWindow())
	if turnErr != nil {
		if errors.Is(turnErr, ErrStopped) {
			if saveErr := r.save(); saveErr != nil {
				r.report("warning: save the close-out turn's spend: %v", saveErr)
			}
			return out, turnErr
		}
		// A canceled run is a person's call, not a close-out problem.
		if ctx.Err() != nil {
			if saveErr := r.save(); saveErr != nil {
				r.report("warning: save the close-out turn's spend: %v", saveErr)
			}
			return out, l.recorder().Stop(stopReason(ctx))
		}
		out.failure = fmt.Errorf("the close-out turn failed: %w", turnErr)
		return out, nil
	}

	content, readErr := os.ReadFile(path) //nolint:gosec // path is inside the run worktree's change folder
	if readErr != nil {
		out.failure = fmt.Errorf("the close-out turn wrote no %s: %w", change.CloseoutFile, readErr)
		return out, nil
	}
	closeout := &change.Closeout{Path: path, Body: string(content)}
	if _, problems := closeout.Sections(); problems != nil {
		out.problems = problems
		//nolint:nilerr // a close-out problem is a result, not a run error
		return out, nil
	}
	return out, nil
}

// closeoutRepairPrompt asks for the close-out again in the same session, naming
// every problem at once.
func closeoutRepairPrompt(path string, problems error) string {
	text := strings.TrimPrefix(problems.Error(), path+": ")
	return fmt.Sprintf(`The close-out at %s is not ready: %s

Rewrite that file in this same session. Keep the "# Close-out" title, and give
every section the contract names real content, or "None." when nothing applies. Write only %s.
`, path, text, path)
}

// closeoutPrompt builds the close-out turn's prompt from what the run already
// wrote: the proposal, the trimmed design, every phase handoff, and the final
// reviewers' notes.
func (r *runner) closeoutPrompt(todo *change.Todo, design *change.Design, path string) (string, error) {
	l := r.lane()
	intent := ""
	var good []string
	var followUps []GateFinding
	if r.run.Gate != nil {
		intent, good = finalReviewContext(r.run.Gate.Verdicts)
		followUps = r.run.Gate.FollowUps
	}
	return renderPrompt(r.prompts.closeout, closeoutPrompt{
		Slug:       r.opts.Slug,
		Proposal:   l.readProposal(),
		Design:     change.TrimDesign(design.Body),
		Handoffs:   l.closeoutHandoffs(todo),
		Intent:     intent,
		Good:       good,
		FollowUps:  followUps,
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

// resetCloseoutTree drops every edit the close-out turns made, including a
// partial close-out from an earlier turn, so nothing half-written reaches the
// branch.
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
		return fmt.Errorf("reset the worktree after the close-out: %w", err)
	}
	r.report("warning: the failed close-out turn changed the worktree; reset it")
	return nil
}
