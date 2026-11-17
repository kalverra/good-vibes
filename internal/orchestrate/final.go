package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/harness"
)

// finalDiffInlineLimit is how much of the full diff a final reviewer prompt
// inlines. Above it the prompt carries the stat and the path to the file.
const finalDiffInlineLimit = 200 * 1024

// finalGate runs the final verify commands and the final review after the last
// phase. A failure or issue goes to the final worker and the gate starts
// again, until it passes or the fix-round budget runs out. The gate saves its
// stage, so a stopped run resumes where it left off with a fresh budget.
func (r *runner) finalGate(ctx context.Context) error {
	commands := r.opts.Config.Implement.Final.Verify
	if r.run.Gate == nil {
		return nil
	}
	if commands.Empty() && (r.run.Final == nil || len(r.run.Final.Reviewers) == 0) {
		return nil
	}
	state := r.run.Gate
	if state.Stage == GateStageApproved {
		return nil
	}
	if r.run.Final == nil || r.run.Final.Worker.Harness == "" {
		return errors.New("final gate has no saved final worker")
	}
	if err := r.useFinalLineup(r.run.Final.Roles()); err != nil {
		return err
	}
	if err := r.syncFinalReviews(); err != nil {
		return err
	}
	l := r.lane()
	// The gate keeps its own attempt and failure budget, so a fix turn after a
	// verify failure does not spend a review round.
	l.budget = &state.Budgets
	l.failsLimit = max(1, commands.MaxFails)
	defer func() {
		l.budget = nil
		l.failsLimit = 0
	}()
	todo, _, err := l.loadTodo()
	if err != nil {
		return err
	}

	var totals Usage
	var lastVerify gate.Result
	verifySkipped := commands.Empty()
	for {
		if err := ctx.Err(); err != nil {
			return l.stopContext(ctx)
		}
		switch state.Stage {
		case GateStageVerify:
			if err := r.finalVerifyStep(ctx, commands, verifySkipped, &lastVerify); err != nil {
				return err
			}
		case GateStageFix:
			roundTotals, err := r.finalFixStep(ctx, todo)
			totals = totals.Add(roundTotals)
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
			return l.stop(fmt.Sprintf("final gate has unknown stage %q", state.Stage))
		}
	}
}

// finalVerifyStep runs the final verify once and moves the gate to review when
// it passes. A failure records the output and moves to a fix turn.
func (r *runner) finalVerifyStep(
	ctx context.Context,
	commands config.VerifyConfig,
	skipped bool,
	lastVerify *gate.Result,
) error {
	gate := r.run.Gate
	if skipped {
		gate.Stage = GateStageReview
		return r.save()
	}
	l := r.lane()
	attempt := max(1, gate.Attempt)
	r.report("final verify, attempt %d", attempt)
	l.progress()
	l.observe(EventVerifyStarted, nil)
	verification := l.verifyCommands(
		ctx,
		commands,
		fmt.Sprintf("verify-final-a%d.log", attempt),
		l.changedSince(r.run.Base),
		&gate.Checks,
		commands.Env,
		nil,
	)
	l.observe(EventVerifyDone, func(event *Event) {
		event.Verify = l.cur().Verify
	})
	if verification.Passed() {
		*lastVerify = verification
		gate.clearGateFailures()
		gate.Stage = GateStageReview
		return r.save()
	}
	r.report("final verify failed: %s", strings.Join(verification.FailedNames(), ", "))
	gate.Verify = verification.Feedback(0)
	gate.nextGateAttempt(verification)
	gate.Stage = GateStageFix
	return r.save()
}

// finalFixStep runs one final worker turn against the saved failure or
// issues, then sends the gate back to verify.
func (r *runner) finalFixStep(ctx context.Context, todo *change.Todo) (Usage, error) {
	gate := r.run.Gate
	if gate.Round > r.run.Final.MaxRounds {
		return Usage{}, r.lane().stop(fmt.Sprintf(
			"max rounds (%d) reached in the final gate",
			r.run.Final.MaxRounds,
		))
	}
	if err := r.lane().gateBudgetStop("the final gate"); err != nil {
		return Usage{}, err
	}
	l := r.lane()
	if err := l.resetReviewScope(change.FinalReviewScope); err != nil {
		return Usage{}, err
	}
	l.beginTask()
	intent, good := finalReviewContext(gate.Verdicts)
	workerErr := l.finalWorkerTurn(ctx, todo, gate.Verify, intent, good, gate.Issues, gate.Attempt)
	totals := l.closeWindow()
	if workerErr != nil {
		return totals, workerErr
	}
	// The fix turn consumed the failure and the issues. A later verify
	// failure records its own output.
	gate.Verify = ""
	gate.Issues = nil
	gate.Stage = GateStageVerify
	return totals, r.save()
}

// finalReviewContext joins the final reviewers' intent and good notes for the
// worker prompt.
func finalReviewContext(verdicts []GateVerdict) (string, []string) {
	intents := make([]string, 0, len(verdicts))
	var good []string
	for _, verdict := range verdicts {
		if intent := strings.TrimSpace(verdict.Intent); intent != "" {
			intents = append(intents, intent)
		}
		good = append(good, verdict.Good...)
	}
	return strings.Join(intents, " "), good
}

// finalReviewStep runs the final reviewers and either approves the gate or
// sends their issues to a fix turn. Guard issues for high-level docs the run
// edited without an amending change join the reviewers' issues first, so a run
// with no final reviewers still enforces them.
func (r *runner) finalReviewStep(
	ctx context.Context,
	todo *change.Todo,
	lastVerify gate.Result,
	verifySkipped bool,
	totals Usage,
) error {
	gate := r.run.Gate
	found, err := r.highLevelIssues()
	if err != nil {
		return err
	}
	if len(r.run.Final.Reviewers) == 0 {
		gate.Verdicts = nil
		return r.finishFinalReview(todo, found, totals)
	}
	if err := r.syncFinalReviews(); err != nil {
		return err
	}
	l := r.lane()
	if err := l.resetReviewScope(change.FinalReviewScope); err != nil {
		return err
	}
	r.report("final review, round %d", gate.Round+1)
	l.progress()
	verdicts, impact, err := l.finalReview(ctx, todo, lastVerify, verifySkipped)
	if err != nil {
		return err
	}
	if err := l.tickApprovedReviews(change.FinalReviewScope, r.run.Final.Reviewers, verdicts); err != nil {
		return err
	}
	gate.Impact = mergeImpactDocs(gate.Impact, impact)
	gate.Verdicts = gateVerdicts(verdicts)
	found = append(found, issues(verdicts)...)
	return r.finishFinalReview(todo, found, totals)
}

// mergeImpactDocs unions doc paths into the gate's impact list, sorted, so the
// record carries every doc any round asked a reviewer to check.
func mergeImpactDocs(existing []string, impact []docs.ImpactDoc) []string {
	seen := make(map[string]bool, len(existing)+len(impact))
	merged := make([]string, 0, len(existing)+len(impact))
	for _, rel := range existing {
		if seen[rel] {
			continue
		}
		seen[rel] = true
		merged = append(merged, rel)
	}
	for _, doc := range impact {
		if seen[doc.Rel] {
			continue
		}
		seen[doc.Rel] = true
		merged = append(merged, doc.Rel)
	}
	slices.Sort(merged)
	return merged
}

// finishFinalReview approves the gate when nothing is wrong, or sends the
// issues to a fix round. The fix round spends the gate's review budget, the
// same as a reviewer rejection.
func (r *runner) finishFinalReview(todo *change.Todo, found []string, totals Usage) error {
	gate := r.run.Gate
	if len(found) == 0 {
		return r.approveFinalGate(todo, totals)
	}
	r.report("%d final issue(s); starting a fix round", len(found))
	gate.Issues = found
	gate.nextReviewRound()
	gate.Stage = GateStageFix
	return r.save()
}

// highLevelIssues reports edits to guarded high-level docs in the run diff that
// this change does not amend. It reads the before copy at the run base and the
// after copy from the run worktree, and it scopes the allowed set to the run's
// own proposal, so another accepted change cannot unlock this run.
func (r *runner) highLevelIssues() ([]string, error) {
	highLevel := r.opts.Config.Docs.HighLevel
	if len(highLevel) == 0 {
		return nil, nil
	}
	worktree := r.lane().worktree
	changed, err := worktree.ChangedSince(r.run.Base)
	if err != nil {
		return nil, fmt.Errorf("read the run diff: %w", err)
	}
	if len(changed) == 0 {
		return nil, nil
	}
	touched := make(map[string]bool, len(changed))
	for _, rel := range changed {
		touched[path.Clean(filepath.ToSlash(rel))] = true
	}
	allowed, err := r.amendedHighLevelDocs()
	if err != nil {
		return nil, err
	}
	var found []string
	for _, name := range r.opts.Config.Docs.HighLevelNames() {
		cfg := highLevel[name]
		if cfg.Path == "" {
			continue
		}
		rel := path.Clean(filepath.ToSlash(cfg.Path))
		if !touched[rel] {
			continue
		}
		base := r.run.Base
		if base == "" {
			base = "HEAD"
		}
		before, err := r.repo.ShowAt(base, rel)
		if err != nil {
			return nil, fmt.Errorf("read %s at %s: %w", rel, base, err)
		}
		abs := filepath.Join(worktree.Dir, filepath.FromSlash(rel))
		violation, blocked, err := docs.GuardOnDisk(name, cfg, before, abs, allowed[name])
		if err != nil {
			return nil, err
		}
		if !blocked {
			continue
		}
		found = append(found, "[Docs] "+violation.Message())
	}
	return found, nil
}

// amendedHighLevelDocs returns the high-level doc names the run's own change
// amends. The unlock rule lives on change.Meta so this path and check read the
// same one.
func (r *runner) amendedHighLevelDocs() (map[string]bool, error) {
	allowed := map[string]bool{}
	c, err := r.lane().changes.Get(r.opts.Slug)
	if err != nil {
		return nil, fmt.Errorf("read the run's change: %w", err)
	}
	proposal, err := c.LoadProposal()
	if err != nil {
		return nil, fmt.Errorf("read the run's proposal: %w", err)
	}
	for _, name := range proposal.Meta.AmendedDocs() {
		allowed[name] = true
	}
	return allowed, nil
}

// gateVerdicts saves the final reviewers' results for the summary and status.
func gateVerdicts(verdicts []Verdict) []GateVerdict {
	saved := make([]GateVerdict, 0, len(verdicts))
	for _, verdict := range verdicts {
		saved = append(saved, GateVerdict{
			Reviewer: verdict.Reviewer,
			Approved: verdict.Approved,
			Intent:   verdict.Intent,
			Good:     verdict.Good,
			Issues:   len(verdict.Issues),
			Docs:     verdict.Docs,
		})
	}
	return saved
}

// docChecks records each impact doc's outcome. A doc the final diff edits is
// updated; the rest carry the still-true reasons from the approving round. A
// doc with neither was not judged.
func docChecks(impact, changed []string, verdicts []GateVerdict) []DocCheck {
	edited := make(map[string]bool, len(changed))
	for _, rel := range changed {
		edited[path.Clean(filepath.ToSlash(rel))] = true
	}
	checks := make([]DocCheck, 0, len(impact))
	for _, rel := range impact {
		check := DocCheck{Path: rel, Updated: edited[rel]}
		if !check.Updated {
			for _, verdict := range verdicts {
				for _, doc := range verdict.Docs {
					if doc.Path != rel || doc.Stale {
						continue
					}
					check.Reasons = append(check.Reasons,
						fmt.Sprintf("%s (%s)", doc.Reason, verdict.Reviewer))
				}
			}
		}
		checks = append(checks, check)
	}
	return checks
}

// approvedDocChecks reads the final diff and builds the doc outcomes. With no
// impact docs it skips the diff and records nothing.
func (r *runner) approvedDocChecks(impact []string, verdicts []GateVerdict) ([]DocCheck, error) {
	if len(impact) == 0 {
		return nil, nil
	}
	changed, err := r.lane().worktree.ChangedSince(r.run.Base)
	if err != nil {
		return nil, fmt.Errorf("read the final doc diff: %w", err)
	}
	return docChecks(impact, changed, verdicts), nil
}

// approveFinalGate writes the final checkpoint when a fix round ran, or folds
// the ticked design into the last checkpoint, then marks the gate approved.
func (r *runner) approveFinalGate(todo *change.Todo, totals Usage) error {
	gate := r.run.Gate
	checked, err := r.approvedDocChecks(gate.Impact, gate.Verdicts)
	if err != nil {
		return err
	}
	gate.Checked = checked
	if (gate.Verify != "" || gate.Attempt > 1) &&
		!checkpointNamed(r.run.Checkpoints, "final") {
		if err := r.saveFinalCheckpoint(todo, totals); err != nil {
			return err
		}
	} else if err := r.foldSummary(); err != nil {
		return err
	}
	gate.Stage = GateStageApproved
	return r.save()
}

// syncFinalReviews keeps `Final review:` checkboxes in design.md aligned with
// the saved final gate reviewer lineup.
func (r *runner) syncFinalReviews() error {
	if r.seq == nil || r.seq.changes == nil || r.run.Final == nil {
		return nil
	}
	return r.lane().syncReviewScope(change.FinalReviewScope, r.run.Final.Reviewers)
}

// useFinalLineup switches the lane to the final gate's lineup. The gate starts
// its own conversations because its worker may differ from the last phase's.
func (r *runner) useFinalLineup(roles Roles) error {
	if err := roles.Validate(); err != nil {
		return fmt.Errorf("final gate roles: %w", err)
	}
	return r.lane().useFinalRoles(roles)
}

// finalWorkerTurn runs one final gate fix turn with every phase handoff and the
// failed verify output or the review issues.
func (l *lane) finalWorkerTurn(
	ctx context.Context,
	todo *change.Todo,
	failure, intent string,
	good, issues []string,
	attempt int,
) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	docs := l.promptDocs("worker", design.Body, func() string { return l.allHandoffs(todo) })
	final := l.r.opts.Config.Implement.Final.Verify
	prompt, err := renderPrompt(l.r.prompts.finalWorker, finalWorkerPrompt{
		Slug:       l.r.opts.Slug,
		Verify:     failure,
		Intent:     intent,
		Good:       good,
		Issues:     issues,
		Handoffs:   docs.Handoff,
		Proposal:   docs.Proposal,
		Design:     docs.Design,
		DesignPath: design.Path,
		Checks:     finalChecksSection(final.Checks, failure != ""),
	})
	if err != nil {
		return l.stop(err.Error())
	}
	return l.workerAttempt(
		ctx,
		prompt,
		fmt.Sprintf("worker-final-a%d.log", attempt),
		fmt.Sprintf("final gate fix, attempt %d", attempt),
		design.Body,
		harness.Step{Kind: StepFinalFix},
	)
}

// finalReview runs every final reviewer against the whole diff since the run
// base. It does not skip a diff that only touches tests and docs: the whole
// change is what these reviewers judge. It returns the impact docs this round
// asked about, so the gate can union them into its record.
func (l *lane) finalReview(
	ctx context.Context,
	todo *change.Todo,
	verification gate.Result,
	verifySkipped bool,
) ([]Verdict, []docs.ImpactDoc, error) {
	diff, err := l.worktree.DiffSince(l.r.run.Base)
	if err != nil {
		return nil, nil, err
	}
	diffPath := filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), "final.diff")
	if err := fsx.WriteFile(diffPath, []byte(diff)); err != nil {
		return nil, nil, fmt.Errorf("write final diff: %w", err)
	}
	large := len(diff) > finalDiffInlineLimit
	stat := ""
	if large {
		stat, err = l.worktree.DiffStatSince(l.r.run.Base)
		if err != nil {
			return nil, nil, err
		}
	}

	preTree, err := l.worktree.Tree()
	if err != nil {
		return nil, nil, err
	}
	design, _, err := l.readDesign()
	if err != nil {
		return nil, nil, err
	}
	proposalBody := l.readProposal()
	handoffs := l.allHandoffs(todo)
	docsMap, touchedDocs, impactDocs, err := l.finalDocs()
	if err != nil {
		return nil, nil, err
	}

	turns := make([]reviewerTurn, 0, len(l.reviewerAdapters()))
	for i, adapter := range l.reviewerAdapters() {
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("final-review-%d.md", i+1)
		path := filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), name)
		_ = os.Remove(path)
		sessionKey := fmt.Sprintf("reviewer-%d-final", i+1)
		// A resumed reviewer conversation already holds the documents and
		// review context. The diff and verify output are new.
		docs := l.promptDocs(sessionKey, design.Body, func() string { return handoffs })
		reviewContext := ""
		reviewDocsMap := ""
		if docs.Fresh {
			// Final reviewers judge the change against the proposal's goals,
			// so they get it even though the design is present.
			docs.Proposal = proposalBody
			reviewContext = l.r.prompts.context
			reviewDocsMap = docsMap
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
			Proposal:      docs.Proposal,
			Design:        docs.Design,
			DesignPath:    design.Path,
			Handoffs:      docs.Handoff,
			Context:       reviewContext,
			DocsMap:       reviewDocsMap,
			TouchedDocs:   touchedDocs,
			ImpactDocs:    impactDocs,
			Verify:        verification.Summary(),
			VerifySkipped: verifySkipped,
			Diff:          diffText,
			DiffStat:      diffStat,
			DiffPath:      diffPath,
			LargeDiff:     large,
			VerdictPath:   path,
		})
		if err != nil {
			return nil, nil, l.stop(err.Error())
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
			step:        harness.Step{Kind: StepFinalReview, Output: path},
		})
	}
	verdicts, err := l.runReviewers(ctx, turns)
	if err != nil {
		return nil, nil, l.stop(err.Error())
	}
	if l.r.prompts.finalDocsAsked {
		verdicts, err = l.reaskDocVerdicts(ctx, verdicts, impactDocs, diffPath)
		if err != nil {
			return nil, nil, l.stop(err.Error())
		}
	}
	applyDocVerdicts(verdicts, impactDocs, l.r.prompts.finalDocsAsked)
	if l.r.prompts.finalDocsAsked {
		missingDocIssues(verdicts, impactDocs)
	}
	if err := l.checkReviewTree(preTree); err != nil {
		return nil, nil, err
	}
	return verdicts, impactDocs, nil
}

// reaskDocVerdicts runs one doc re-ask turn for each reviewer that left listed
// docs without a readable verdict. The turn resumes the reviewer's own session
// and writes a separate final-review-N-docs.md, so it cannot change the
// reviewer's approve or changes answer; the binary merges only its doc verdicts
// in. A reviewer gets at most one re-ask per round: a doc still missing after it
// becomes one issue in missingDocIssues.
func (l *lane) reaskDocVerdicts(
	ctx context.Context,
	verdicts []Verdict,
	impact []docs.ImpactDoc,
	diffPath string,
) ([]Verdict, error) {
	if len(impact) == 0 {
		return verdicts, nil
	}
	turns := make([]reviewerTurn, 0, len(verdicts))
	for i := range verdicts {
		missing := missingImpactDocs(verdicts[i].Docs, impact)
		if len(missing) == 0 {
			continue
		}
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("final-review-%d-docs.md", i+1)
		path := filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), name)
		_ = os.Remove(path)
		l.r.report(
			"final review: reviewer %d left %d doc(s) without a verdict; asking again",
			i+1,
			len(missing),
		)
		prompt, err := renderPrompt(l.r.prompts.finalReviewerDocs, finalReviewerDocsPrompt{
			Slug:        l.r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			MissingDocs: missing,
			DiffPath:    diffPath,
			OutputPath:  path,
		})
		if err != nil {
			return nil, err
		}
		turns = append(turns, reviewerTurn{
			adapter:     l.reviewerAdapters()[i],
			reviewer:    role.String(),
			role:        role,
			roleKey:     fmt.Sprintf("reviewer-%d", i+1),
			path:        path,
			archivePath: filepath.Join(l.r.runs.Dir(l.runID()), name),
			sessionKey:  fmt.Sprintf("reviewer-%d-final", i+1),
			logName:     fmt.Sprintf("final-review-%d-docs.log", i+1),
			prompt:      prompt,
			model:       modelFor(l.r.opts.Config, role),
			step:        harness.Step{Kind: StepFinalReview, Output: path},
			agent:       i + 1,
			docsOnly:    true,
		})
	}
	if len(turns) == 0 {
		return verdicts, nil
	}
	answers, err := l.runReviewers(ctx, turns)
	if err != nil {
		return nil, err
	}
	for i, turn := range turns {
		if i >= len(answers) {
			break
		}
		target := turn.agent - 1
		verdicts[target].Docs = append(verdicts[target].Docs, answers[i].Docs...)
	}
	return verdicts, nil
}

// finalDocs returns the docs map, the docs paths the run diff touches, and the
// docs whose coverage the diff hit without editing them. The map and impact
// list come from a fresh scan of the worktree, so a run that forgot `docs
// index` still gives reviewers the true map. A failed scan costs both, not the
// run: docs context is advice.
func (l *lane) finalDocs() (string, []string, []docs.ImpactDoc, error) {
	changed, err := l.worktree.ChangedSince(l.r.run.Base)
	if err != nil {
		return "", nil, nil, fmt.Errorf("read the run's doc changes: %w", err)
	}
	tree := docs.NewTree(l.worktree.Dir, l.r.opts.Config.Docs)
	touched := touchedDocs(changed, tree, l.r.opts.Config.Docs.HighLevel)
	scan, err := tree.Scan()
	if err != nil {
		l.r.report("final review: docs map unavailable: %v", err)
		return "", touched, nil, nil
	}
	return string(scan.LLMSTxt(l.r.repo.ProjectName())), touched, scan.Impact(changed), nil
}

// touchedDocs filters the run diff to the docs tree and the configured
// high-level docs, in sorted order.
func touchedDocs(changed []string, tree *docs.Tree, highLevel map[string]config.HighLevelDoc) []string {
	root, err := filepath.Rel(tree.ProjectDir, tree.Root)
	if err != nil {
		root = tree.Config.Root
	}
	root = path.Clean(filepath.ToSlash(root))
	configured := make(map[string]bool, len(highLevel))
	for _, doc := range highLevel {
		if doc.Path == "" {
			continue
		}
		configured[path.Clean(filepath.ToSlash(doc.Path))] = true
	}
	seen := make(map[string]bool, len(changed))
	var touched []string
	for _, rel := range changed {
		rel = path.Clean(filepath.ToSlash(rel))
		if seen[rel] {
			continue
		}
		if root != "." && !withinDir(rel, root) && !configured[rel] {
			continue
		}
		seen[rel] = true
		touched = append(touched, rel)
	}
	slices.Sort(touched)
	return touched
}

// allHandoffs joins the forward-looking sections of every phase handoff the
// run wrote.
func (l *lane) allHandoffs(todo *change.Todo) string {
	var parts []string
	for _, phase := range todo.Phases {
		if len(phase.Tasks) == 0 {
			continue
		}
		body := change.ForwardHandoff(readHandoffFile(filepath.Join(
			l.changes.Dir(l.r.opts.Slug),
			change.HandoffsDir,
			fmt.Sprintf("phase-%d.md", phase.Number),
		)))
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
func (r *runner) saveFinalCheckpoint(todo *change.Todo, totals Usage) error {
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
	r.run.Step = ""
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:      name,
		Ref:       snapshot.Ref,
		Commit:    snapshot.Commit,
		Tree:      snapshot.Tree,
		Phase:     last.Number,
		PhaseName: last.Name,
		Final:     true,
		Message:   message,
		Usage:     totals,
		At:        r.opts.Now().UTC().Format(time.RFC3339),
	})
	if err := r.materialize(); err != nil {
		return err
	}
	r.report("final gate approved (%s)", name)
	return nil
}
