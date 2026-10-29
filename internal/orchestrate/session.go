package orchestrate

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/harness"
)

// workerTurn runs one worker attempt for a task and undoes forbidden edits.
func (r *runner) workerTurn(
	ctx context.Context,
	designBody string,
	phase change.Phase,
	task change.Task,
	global int,
) error {
	prompt := renderWorker(workerPrompt{
		Slug:       r.opts.Slug,
		Mode:       r.mode.Name,
		Phase:      phase,
		Task:       task,
		TaskIndex:  r.run.Task,
		Global:     global,
		Design:     designBody,
		Handoff:    r.latestHandoff(),
		Feedback:   r.feedback(),
		Verify:     r.opts.Config.Implement.Verify,
		DesignPath: filepath.Join(r.changes.Dir(r.opts.Slug), change.DesignFile),
	})
	name := fmt.Sprintf("worker-p%d-t%d-r%d.log", phase.Number, global, r.run.Round)
	if err := r.runWorker(ctx, prompt, name); err != nil {
		return err
	}
	return r.afterTurn(designBody)
}

// runWorker runs the worker adapter and keeps its session for the phase.
func (r *runner) runWorker(ctx context.Context, prompt, logName string) error {
	role := r.mode.Worker
	req := harness.Request{
		Dir:           r.worktree.Dir,
		Prompt:        prompt,
		Mode:          harness.Batch,
		Model:         harnessOptions(r.opts.Config, role.Harness).Model(role.Tier),
		Session:       r.run.Sessions["worker"],
		Permissions:   r.workerPermissions(),
		Role:          "worker",
		ResumePending: r.resumePending("worker"),
	}
	result, err := r.callHarness(ctx, r.worker, req, "worker", logName, true)
	if err != nil {
		return r.stop(err.Error())
	}
	if result.Blocked {
		return r.stopBlocked("worker", result.Agent, result.Prompted)
	}
	if err := r.clearPending("worker"); err != nil {
		return err
	}
	if result.Session != "" {
		r.run.Sessions["worker"] = result.Session
	}
	return nil
}

// workerPermissions is Edit unless the project opted into yolo.
func (r *runner) workerPermissions() harness.Permissions {
	if r.opts.Config.Implement.Permissions == "yolo" {
		return harness.Yolo
	}
	return harness.Edit
}

// afterTurn resets anything the worker did that only the binary may do.
func (r *runner) afterTurn(designBefore string) error {
	if err := r.revertAgentTicks(designBefore, filepath.Join(
		r.changes.Dir(r.opts.Slug), change.DesignFile,
	)); err != nil {
		return err
	}
	return r.restoreBranch()
}

// revertAgentTicks un-ticks boxes the worker ticked.
func (r *runner) revertAgentTicks(designBefore, designPath string) error {
	after, err := os.ReadFile(designPath) //nolint:gosec // worktree file
	if err != nil {
		return r.stop(fmt.Sprintf("read design after the turn: %v", err))
	}
	body, reverted, err := change.RevertTicks(designBefore, string(after))
	if err != nil {
		return r.stop(fmt.Sprintf("design TODO no longer parses: %v", err))
	}
	if len(reverted) == 0 {
		return nil
	}
	if err := fsx.WriteFile(designPath, []byte(body)); err != nil {
		return err
	}
	r.report("warning: reset %d checkbox(es) the worker ticked: %s",
		len(reverted), strings.Join(reverted, ", "))
	return nil
}

// restoreBranch rewinds a branch the worker moved. The working tree keeps its
// changes, so no work is lost.
func (r *runner) restoreBranch() error {
	expected := r.run.BranchHead
	if expected == "" {
		expected = r.run.Base
	}
	head, err := r.worktree.Head()
	if err != nil {
		return err
	}
	if head == expected {
		return nil
	}
	if err := r.worktree.ResetMixed(expected); err != nil {
		return r.stop(fmt.Sprintf("reset branch after the worker moved it: %v", err))
	}
	r.report("warning: the worker moved branch %s; reset to %s and kept the working tree",
		r.run.Branch, shortCommit(expected))
	return nil
}

// feedback reads the current feedback file, if any.
func (r *runner) feedback() string {
	content, err := os.ReadFile(filepath.Join(r.runs.Dir(r.run.ID), "feedback.md"))
	if err != nil {
		return ""
	}
	return string(content)
}

// runVerify runs the project's verify commands in the worktree.
func (r *runner) runVerify(ctx context.Context) VerifyResult {
	verification := verify(ctx, r.worktree.Dir, r.opts.Config.Implement.Verify)
	if verification.Passed {
		r.run.Verify = "passed"
	} else {
		r.run.Verify = "failed: " + verification.Failed
	}
	if err := fsx.WriteFile(
		filepath.Join(r.runs.Dir(r.run.ID), fmt.Sprintf("verify-r%d.log", r.run.Round)),
		[]byte(verification.Output),
	); err != nil {
		r.report("warning: write verify log: %v", err)
	}
	return verification
}

// review runs every reviewer and returns their verdicts.
func (r *runner) review(
	ctx context.Context,
	task change.Task,
	global int,
	verification VerifyResult,
) ([]Verdict, error) {
	base := r.run.Base
	if len(r.run.Checkpoints) > 0 {
		base = r.run.Checkpoints[len(r.run.Checkpoints)-1].Commit
	}
	diff, err := r.worktree.DiffSince(base)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(diff) == "" {
		r.report("no changes since the last checkpoint; skipping reviewers")
		return nil, nil
	}
	preTree, err := r.worktree.Tree()
	if err != nil {
		return nil, err
	}

	turns := make([]reviewerTurn, 0, len(r.reviewers))
	for i, adapter := range r.reviewers {
		role := r.mode.Reviewers[i]
		name := fmt.Sprintf("review-t%d-r%d-%d.md", global, r.run.Round, i+1)
		path := filepath.Join(r.worktree.Dir, ".good-vibes", "runs", r.run.ID, name)
		_ = os.Remove(path)
		turns = append(turns, reviewerTurn{
			adapter:     adapter,
			reviewer:    role.String(),
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(r.runs.Dir(r.run.ID), name),
			sessionKey:  r.reviewerSessionKey(i),
			logName:     fmt.Sprintf("review-p%d-t%d-r%d-%d.log", r.run.Phase, global, r.run.Round, i+1),
			prompt: renderReviewer(reviewerPrompt{
				Slug:        r.opts.Slug,
				Mode:        r.mode.Name,
				Reviewer:    role.String(),
				Number:      i + 1,
				Task:        task.Text,
				Diff:        diff,
				Verify:      verification.Output,
				VerdictPath: path,
			}),
			model: harnessOptions(r.opts.Config, role.Harness).Model(role.Tier),
		})
	}
	verdicts, err := r.runReviewers(ctx, turns)
	if err != nil {
		return nil, r.stop(err.Error())
	}
	if err := r.checkReviewTree(preTree); err != nil {
		return nil, err
	}
	return verdicts, nil
}

// reviewHandoff asks reviewers to check the phase handoff.
func (r *runner) reviewHandoff(
	ctx context.Context,
	phase change.Phase,
	handoff string,
) ([]Verdict, error) {
	if len(r.reviewers) == 0 {
		return nil, nil
	}
	preTree, err := r.worktree.Tree()
	if err != nil {
		return nil, err
	}
	turns := make([]reviewerTurn, 0, len(r.reviewers))
	for i, adapter := range r.reviewers {
		role := r.mode.Reviewers[i]
		name := fmt.Sprintf("handoff-p%d-%d.md", phase.Number, i+1)
		path := filepath.Join(r.worktree.Dir, ".good-vibes", "runs", r.run.ID, name)
		_ = os.Remove(path)
		turns = append(turns, reviewerTurn{
			adapter:     adapter,
			reviewer:    role.String(),
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(r.runs.Dir(r.run.ID), name),
			sessionKey:  r.reviewerSessionKey(i),
			logName:     fmt.Sprintf("handoff-review-p%d-%d.log", phase.Number, i+1),
			prompt: renderHandoffReview(handoffReviewPrompt{
				Slug:        r.opts.Slug,
				Mode:        r.mode.Name,
				Reviewer:    role.String(),
				Number:      i + 1,
				Phase:       phase,
				Handoff:     handoff,
				VerdictPath: path,
			}),
			model: harnessOptions(r.opts.Config, role.Harness).Model(role.Tier),
		})
	}
	verdicts, err := r.runReviewers(ctx, turns)
	if err != nil {
		return nil, r.stop(err.Error())
	}
	if err := r.checkReviewTree(preTree); err != nil {
		return nil, err
	}
	return verdicts, nil
}

// reviewerTurn is one reviewer request.
type reviewerTurn struct {
	adapter     harness.Adapter
	reviewer    string
	roleKey     string
	path        string
	archivePath string
	sessionKey  string
	logName     string
	prompt      string
	model       string
}

// reviewerOutcome is one reviewer's result.
type reviewerOutcome struct {
	verdict  Verdict
	session  string
	blocked  bool
	prompted bool
	agent    string
	err      error
}

// runReviewers runs reviewers in parallel and collects their verdicts. Their
// streams go to transcripts only, so a shared terminal writer is not raced.
func (r *runner) runReviewers(ctx context.Context, turns []reviewerTurn) ([]Verdict, error) {
	outcomes := make([]reviewerOutcome, len(turns))
	var wg sync.WaitGroup
	for i := range turns {
		wg.Go(func() {
			turn := turns[i]
			req := harness.Request{
				Dir:           r.worktree.Dir,
				Prompt:        turn.prompt,
				Mode:          harness.Batch,
				Model:         turn.model,
				Session:       r.run.Sessions[turn.sessionKey],
				Permissions:   harness.Edit,
				Role:          turn.roleKey,
				ResumePending: r.resumePending(turn.roleKey),
			}
			result, err := r.callHarness(ctx, turn.adapter, req, "reviewer", turn.logName, false)
			if err != nil {
				outcomes[i] = reviewerOutcome{err: err}
				return
			}
			if result.Blocked {
				outcomes[i] = reviewerOutcome{blocked: true, prompted: result.Prompted, agent: result.Agent}
				return
			}
			archiveVerdict(turn.path, turn.archivePath)
			verdict := requireVerdict(turn.path, turn.reviewer)
			outcomes[i] = reviewerOutcome{verdict: verdict, session: result.Session}
		})
	}
	wg.Wait()

	verdicts := make([]Verdict, 0, len(turns))
	blockedRole, blockedAgent, blockedPrompted := "", "", false
	for i, outcome := range outcomes {
		if outcome.err != nil {
			return nil, fmt.Errorf("reviewer %d: %w", i+1, outcome.err)
		}
		if outcome.blocked {
			if blockedRole == "" {
				blockedRole, blockedAgent, blockedPrompted = turns[i].roleKey, outcome.agent, outcome.prompted
			}
			continue
		}
		if outcome.session != "" {
			r.run.Sessions[turns[i].sessionKey] = outcome.session
		}
		if err := r.clearPending(turns[i].roleKey); err != nil {
			return nil, err
		}
		verdicts = append(verdicts, outcome.verdict)
	}
	if blockedRole != "" {
		return nil, r.stopBlocked(blockedRole, blockedAgent, blockedPrompted)
	}
	return verdicts, nil
}

// reviewerSessionKey keeps a reviewer session for a phase or a task.
func (r *runner) reviewerSessionKey(index int) string {
	if r.opts.Config.Implement.ReviewerSession == "task" {
		return fmt.Sprintf("reviewer-%d-t%d", index+1, r.run.Task)
	}
	return fmt.Sprintf("reviewer-%d-p%d", index+1, r.run.Phase)
}

// checkReviewTree enforces the reviewer's read-only rule. A reviewer that
// changed the worktree is undone and the run stops.
func (r *runner) checkReviewTree(preTree string) error {
	postTree, err := r.worktree.Tree()
	if err != nil {
		return err
	}
	if postTree == preTree {
		return nil
	}
	if err := r.worktree.ResetToTree(preTree); err != nil {
		return r.stop(fmt.Sprintf("a reviewer changed the worktree and the reset failed: %v", err))
	}
	return r.stop("a reviewer changed the worktree; its changes were reset")
}

// callHarness runs one adapter turn with a timeout and a transcript.
func (r *runner) callHarness(
	ctx context.Context,
	adapter harness.Adapter,
	req harness.Request,
	role string,
	logName string,
	stream bool,
) (harness.Result, error) {
	logFile, err := r.openLog(logName)
	if err != nil {
		return harness.Result{}, err
	}
	defer func() { _ = logFile.Close() }()

	if stream {
		req.Stdout = io.MultiWriter(logFile, r.opts.Stdout)
		req.Stderr = io.MultiWriter(logFile, r.opts.Stderr)
	} else {
		req.Stdout = logFile
		req.Stderr = logFile
	}

	callCtx := ctx
	if r.callTimeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, r.callTimeout)
		defer cancel()
	}
	result, runErr := adapter.Run(callCtx, req)
	if runErr != nil {
		if callCtx.Err() != nil && ctx.Err() == nil {
			return result, fmt.Errorf("%s timed out after %s", role, r.callTimeout)
		}
		return result, fmt.Errorf("%s: %w", role, runErr)
	}
	if result.ExitCode != 0 {
		return result, fmt.Errorf("%s exited with code %d", role, result.ExitCode)
	}
	return result, nil
}

// archiveVerdict copies a reviewer's file into the run folder, where it
// survives the worktree. Reviewers write inside the worktree because a harness
// sandbox will not let them write outside it.
func archiveVerdict(source, target string) {
	content, err := os.ReadFile(source) //nolint:gosec // run folder path
	if err != nil {
		return
	}
	_ = fsx.WriteFile(target, content)
}

// openLog creates one run transcript.
func (r *runner) openLog(name string) (*os.File, error) {
	path := filepath.Join(r.runs.Dir(r.run.ID), name)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) //nolint:gosec // run folder
	if err != nil {
		return nil, fmt.Errorf("open transcript %s: %w", path, err)
	}
	return file, nil
}
