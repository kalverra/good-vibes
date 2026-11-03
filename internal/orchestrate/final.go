package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
)

// finalDiffInlineLimit is how much of the full diff a final reviewer prompt
// inlines. Above it the prompt carries the stat and the path to the file.
const finalDiffInlineLimit = 200 * 1024

// finalGate runs the final verify commands and the final review after the last
// phase. A failure or blocker goes to the final worker and the gate starts
// again, until it passes or the fix-round budget runs out. The gate saves its
// stage, so a stopped run resumes where it left off with a fresh budget.
func (r *runner) finalGate(ctx context.Context) error {
	commands := r.opts.Config.Implement.Final.Verify
	if r.run.Gate == nil {
		return nil
	}
	if len(commands) == 0 && (r.run.Final == nil || len(r.run.Final.Reviewers) == 0) {
		return nil
	}
	gate := r.run.Gate
	if gate.Stage == GateStageApproved {
		return nil
	}
	if r.run.Final == nil || r.run.Final.Worker.Harness == "" {
		return errors.New("final gate has no saved final worker")
	}
	if err := r.useFinalLineup(r.run.Final.Roles()); err != nil {
		return err
	}
	l := r.lane()
	todo, _, err := l.loadTodo()
	if err != nil {
		return err
	}

	var totals taskUsageTotals
	var lastVerify VerifyResult
	verifySkipped := len(commands) == 0
	for {
		if err := ctx.Err(); err != nil {
			return l.stopContext(ctx)
		}
		switch gate.Stage {
		case GateStageVerify:
			if err := r.finalVerifyStep(ctx, commands, verifySkipped, &lastVerify); err != nil {
				return err
			}
		case GateStageFix:
			roundTotals, err := r.finalFixStep(ctx, todo)
			totals = addTotals(totals, roundTotals)
			if err != nil {
				return err
			}
		case GateStageReview:
			if err := r.finalReviewStep(ctx, todo, lastVerify, verifySkipped, totals); err != nil {
				return err
			}
		case GateStageApproved:
			return nil
		default:
			return l.stop(fmt.Sprintf("final gate has unknown stage %q", gate.Stage))
		}
	}
}

// finalVerifyStep runs the final verify once and moves the gate to review when
// it passes. A failure records the output and moves to a fix turn.
func (r *runner) finalVerifyStep(
	ctx context.Context,
	commands []string,
	skipped bool,
	lastVerify *VerifyResult,
) error {
	gate := r.run.Gate
	if skipped {
		gate.Stage = GateStageReview
		return r.save()
	}
	l := r.lane()
	attempt := gate.Round + 1
	r.report("final verify, round %d", attempt)
	l.progress()
	l.observe(EventVerifyStarted, nil)
	verification := l.verifyCommands(
		ctx,
		commands,
		fmt.Sprintf("verify-final-r%d.log", attempt),
	)
	l.observe(EventVerifyDone, func(event *Event) {
		event.Verify = l.cur().Verify
	})
	if verification.Passed {
		*lastVerify = verification
		gate.Stage = GateStageReview
		return r.save()
	}
	r.report("final verify failed: %s", verification.Failed)
	gate.Verify = verification.Output
	gate.Stage = GateStageFix
	return r.save()
}

// finalFixStep runs one final worker turn against the saved failure or
// blockers, then sends the gate back to verify.
func (r *runner) finalFixStep(ctx context.Context, todo *change.Todo) (taskUsageTotals, error) {
	gate := r.run.Gate
	if gate.Round >= r.run.Final.MaxRounds {
		return taskUsageTotals{}, r.lane().stop(fmt.Sprintf(
			"max rounds (%d) reached in the final gate",
			r.run.Final.MaxRounds,
		))
	}
	gate.Round++
	if err := r.save(); err != nil {
		return taskUsageTotals{}, err
	}
	l := r.lane()
	l.beginTask()
	workerErr := l.finalWorkerTurn(ctx, todo, gate.Verify, gate.Blockers, gate.Round)
	totals := l.taskTotals()
	l.clearTask()
	if workerErr != nil {
		return totals, workerErr
	}
	// The fix turn consumed the failure and the blockers. A later verify
	// failure records its own output.
	gate.Verify = ""
	gate.Blockers = nil
	gate.Stage = GateStageVerify
	return totals, r.save()
}

// finalReviewStep runs the final reviewers and either approves the gate or
// sends their blockers to a fix turn.
func (r *runner) finalReviewStep(
	ctx context.Context,
	todo *change.Todo,
	lastVerify VerifyResult,
	verifySkipped bool,
	totals taskUsageTotals,
) error {
	gate := r.run.Gate
	if len(r.run.Final.Reviewers) == 0 {
		gate.Verdicts = nil
		return r.approveFinalGate(todo, totals)
	}
	l := r.lane()
	r.report("final review, round %d", gate.Round+1)
	l.progress()
	verdicts, err := l.finalReview(ctx, todo, lastVerify, verifySkipped)
	if err != nil {
		return err
	}
	gate.Verdicts = gateVerdicts(verdicts)
	l.recordFinalNits(verdicts)
	found := blockers(verdicts)
	if len(found) == 0 {
		return r.approveFinalGate(todo, totals)
	}
	r.report("%d final blocker(s); starting a fix round", len(found))
	gate.Blockers = found
	gate.Stage = GateStageFix
	return r.save()
}

// gateVerdicts saves the final reviewers' results for the summary and status.
func gateVerdicts(verdicts []Verdict) []GateVerdict {
	saved := make([]GateVerdict, 0, len(verdicts))
	for _, verdict := range verdicts {
		saved = append(saved, GateVerdict{
			Reviewer: verdict.Reviewer,
			Approved: verdict.Approved,
			Blockers: len(verdict.Blockers),
			Nits:     len(verdict.Nits),
		})
	}
	return saved
}

// approveFinalGate writes the final checkpoint when a fix round ran, then marks
// the gate approved.
func (r *runner) approveFinalGate(todo *change.Todo, totals taskUsageTotals) error {
	gate := r.run.Gate
	if (gate.Verify != "" || gate.Round > 0) && !checkpointNamed(r.run.Checkpoints, "final") {
		if err := r.saveFinalCheckpoint(todo, totals); err != nil {
			return err
		}
	}
	gate.Stage = GateStageApproved
	return r.save()
}

// useFinalLineup switches the lane to the final gate's lineup. The gate starts
// its own conversations because its worker may differ from the last phase's.
func (r *runner) useFinalLineup(roles Roles) error {
	if err := roles.Validate(); err != nil {
		return fmt.Errorf("final gate roles: %w", err)
	}
	if !sameAgents(roles, r.roles) {
		r.clearRoleSessions()
	}
	r.roles = roles
	return r.resolveAdapters(r.opts.Config)
}

// finalWorkerTurn runs one final gate fix turn with every phase handoff and the
// failed verify output or the review blockers.
func (l *lane) finalWorkerTurn(
	ctx context.Context,
	todo *change.Todo,
	failure string,
	blockers []string,
	round int,
) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	// A resumed final worker conversation already holds these documents.
	proposal, designText, handoffs := l.readProposal(), design.Body, l.allHandoffs(todo)
	if l.cur().Sessions["worker"] != "" {
		proposal, designText, handoffs = "", "", ""
	}
	prompt, err := renderPrompt(l.r.prompts.finalWorker, finalWorkerPrompt{
		Slug:           l.r.opts.Slug,
		Verify:         failure,
		Blockers:       blockers,
		Handoffs:       handoffs,
		Proposal:       proposal,
		Design:         designText,
		DesignPath:     design.Path,
		VerifyCommands: l.r.opts.Config.Implement.Final.Verify,
	})
	if err != nil {
		return l.stop(err.Error())
	}
	return l.workerAttempt(
		ctx,
		prompt,
		fmt.Sprintf("worker-final-r%d.log", round),
		fmt.Sprintf("final gate fix, round %d", round),
		design.Body,
	)
}

// finalReview runs every final reviewer against the whole diff since the run
// base. It does not skip a diff that only touches tests and docs: the whole
// change is what these reviewers judge.
func (l *lane) finalReview(
	ctx context.Context,
	todo *change.Todo,
	verification VerifyResult,
	verifySkipped bool,
) ([]Verdict, error) {
	diff, err := l.worktree.DiffSince(l.r.run.Base)
	if err != nil {
		return nil, err
	}
	diffPath := filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), "final.diff")
	if err := fsx.WriteFile(diffPath, []byte(diff)); err != nil {
		return nil, fmt.Errorf("write final diff: %w", err)
	}
	large := len(diff) > finalDiffInlineLimit
	stat := ""
	if large {
		stat, err = l.worktree.DiffStatSince(l.r.run.Base)
		if err != nil {
			return nil, err
		}
	}

	preTree, err := l.worktree.Tree()
	if err != nil {
		return nil, err
	}
	design, _, err := l.readDesign()
	if err != nil {
		return nil, err
	}
	proposalBody := l.readProposal()
	designBody := design.Body
	handoffs := l.allHandoffs(todo)

	turns := make([]reviewerTurn, 0, len(l.reviewerAdapters()))
	for i, adapter := range l.reviewerAdapters() {
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("final-review-%d.md", i+1)
		path := filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), name)
		_ = os.Remove(path)
		sessionKey := fmt.Sprintf("reviewer-%d-final", i+1)
		// A resumed reviewer conversation already holds the proposal, design,
		// handoffs, and review context. The diff and verify output are new.
		proposal, designText, handoffText, reviewContext := "", "", "", ""
		if l.cur().Sessions[sessionKey] == "" {
			proposal, designText = proposalBody, designBody
			handoffText, reviewContext = handoffs, l.r.prompts.context
		}
		diffText := diff
		diffStat := ""
		if large {
			diffText, diffStat = "", stat
		}
		prompt, err := renderPrompt(l.r.prompts.finalReviewer, finalReviewerPrompt{
			Slug:          l.r.opts.Slug,
			Reviewer:      role.String(),
			Number:        i + 1,
			Proposal:      proposal,
			Design:        designText,
			DesignPath:    design.Path,
			Handoffs:      handoffText,
			Context:       reviewContext,
			Verify:        verification.Output,
			VerifySkipped: verifySkipped,
			Diff:          diffText,
			DiffStat:      diffStat,
			DiffPath:      diffPath,
			LargeDiff:     large,
			VerdictPath:   path,
		})
		if err != nil {
			return nil, l.stop(err.Error())
		}
		turns = append(turns, reviewerTurn{
			adapter:     adapter,
			reviewer:    role.String(),
			role:        role,
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(l.r.runs.Dir(l.runID()), name),
			sessionKey:  sessionKey,
			logName:     fmt.Sprintf("final-review-%d.log", i+1),
			prompt:      prompt,
			model:       modelFor(l.r.opts.Config, role),
		})
	}
	verdicts, err := l.runReviewers(ctx, turns)
	if err != nil {
		return nil, l.stop(err.Error())
	}
	if err := l.checkReviewTree(preTree); err != nil {
		return nil, err
	}
	return verdicts, nil
}

// recordFinalNits keeps the final review's non-blocking notes. A resumed or
// repeated review may report the same nit again, so each note is added once.
func (l *lane) recordFinalNits(verdicts []Verdict) {
	for _, verdict := range verdicts {
		for _, nit := range verdict.Nits {
			entry := "final review: " + nit
			if slices.Contains(l.cur().Nits, entry) {
				continue
			}
			l.cur().Nits = append(l.cur().Nits, entry)
		}
	}
}

// allHandoffs joins every phase handoff the run wrote.
func (l *lane) allHandoffs(todo *change.Todo) string {
	var parts []string
	for _, phase := range todo.Phases {
		if len(phase.Tasks) == 0 {
			continue
		}
		body := readHandoffFile(filepath.Join(
			l.changes.Dir(l.r.opts.Slug),
			change.HandoffsDir,
			fmt.Sprintf("phase-%d.md", phase.Number),
		))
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

// saveFinalCheckpoint records the final gate fix as its own checkpoint under
// the last phase. Its task is zero because no task produced it.
func (r *runner) saveFinalCheckpoint(todo *change.Todo, totals taskUsageTotals) error {
	last, ok := lastPhaseWithTasks(todo)
	if !ok {
		return errors.New("final gate: the design has no phase to file the checkpoint under")
	}
	name := "final"
	message := "Final gate fixes"
	ref := fmt.Sprintf("refs/good-vibes/%s/%s", r.opts.Slug, name)
	snapshot, err := r.worktree.Snapshot(ref, message)
	if err != nil {
		return fmt.Errorf("checkpoint final: %w", err)
	}
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:            name,
		Ref:             snapshot.Ref,
		Commit:          snapshot.Commit,
		Tree:            snapshot.Tree,
		Phase:           last.Number,
		PhaseName:       last.Name,
		Final:           true,
		Message:         message,
		DurationMS:      totals.duration.Milliseconds(),
		CostUSD:         totals.costUSD,
		HasCost:         totals.hasCost,
		InputTokens:     totals.inputTokens,
		OutputTokens:    totals.outputTokens,
		CacheReadTokens: totals.cacheReadTokens,
		At:              r.opts.Now().UTC().Format(time.RFC3339),
	})
	if err := r.lane().materialize(); err != nil {
		return err
	}
	r.report("final gate approved (%s)", name)
	return nil
}
