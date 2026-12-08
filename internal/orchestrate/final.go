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

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/harness"
)

// finalGate runs the final verify commands and the final review after the last
// phase. A failure or issue goes to the final worker and the gate starts
// again, until it passes or the fix-round budget runs out. The gate saves its
// stage, so a stopped run resumes where it left off with a fresh budget.
func (r *runner) finalGate(ctx context.Context) error {
	commands := r.policy.FinalVerify
	if r.run.Gate == nil {
		return nil
	}
	if commands.Empty() && (r.run.Final == nil || len(r.run.Final.Reviewers) == 0) {
		return nil
	}
	// The wrapper leaves an empty final gate empty, so it never turns verify on
	// for a gate that only reviews.
	commands = r.withFix(commands, true)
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
	switch state.Stage {
	case GateStageSync, GateStageVerify, GateStageFix, GateStageReview, GateStageApproved:
	default:
		return l.recorder().Stop(fmt.Sprintf("final gate has unknown stage %q", state.Stage))
	}
	todo, _, err := l.loadTodo()
	if err != nil {
		return err
	}
	// A spent final review budget stops only because its findings still block.
	// The resume flag accepts them as follow-ups and approves without another
	// reviewer turn. Any other stop, such as a failed verify or an interrupted
	// fix, must run its gate: code the last round did not judge is unverified.
	if r.opts.Plan != nil && r.opts.Plan.AcceptFindings {
		if !r.run.CanAcceptFindings() {
			return errors.New(
				"--accept-findings needs a final gate stopped for a spent round budget with open findings; " +
					"resume without the flag to run the gate",
			)
		}
		return r.acceptFinalFindings(todo)
	}
	if state.BudgetSpent {
		// The resume gets a fresh round budget, so the old spent stop no longer
		// applies. Clear it before the gate continues.
		state.BudgetSpent = false
		if err := r.save(); err != nil {
			return err
		}
	}

	verifySkipped := commands.Empty()
	var verifyFn func(ctx context.Context) gate.Result
	if !verifySkipped {
		verifyFn = func(ctx context.Context) gate.Result {
			return r.finalVerify(ctx, l, commands, state)
		}
	}

	return runRounds(ctx, l, roundSpec{
		label:     "the final gate",
		roundsMsg: "in the final gate",
		round:     &state.Round,
		maxRounds: r.run.Final.MaxRounds,
		budgets:   &state.Budgets,
		maxFails:  r.policy.FinalMaxVerifyFails(),
		stage:     &gateStage{gate: state},
		feedback:  &gateFeedback{gate: state},
		save:      r.save,
		msgs: roundMessages{
			verifyFailed: "final verify failed",
			issues:       "%d final issue(s); starting a fix round",
		},
		work: func(ctx context.Context) error {
			if err := l.resetReviewScope(change.FinalReviewScope); err != nil {
				return err
			}
			l.beginTask()
			intent, good := finalReviewContext(state.Verdicts)
			workerErr := l.finalWorkerTurn(ctx, todo, state.Verify, intent, good, state.Issues, state.Attempt)
			state.Spent = state.Spent.Add(l.closeWindow())
			return workerErr
		},
		verify: verifyFn,
		review: func(ctx context.Context, lastVerify gate.Result) (reviewOutcome, error) {
			highLevel, err := r.highLevelIssues()
			if err != nil {
				return reviewOutcome{}, err
			}
			if len(r.run.Final.Reviewers) == 0 {
				state.Verdicts = nil
				blocking, deferred := r.policy.splitFinalFindings(
					gateFindings(nil, highLevel),
					state.Round+1,
				)
				state.Findings = blocking
				state.deferFindings(deferred)
				state.Reviewed, err = l.worktree.Tree()
				if err != nil {
					return reviewOutcome{}, err
				}
				return reviewOutcome{issues: findingTexts(blocking)}, nil
			}
			if err := r.syncFinalReviews(); err != nil {
				return reviewOutcome{}, err
			}
			if err := l.resetReviewScope(change.FinalReviewScope); err != nil {
				return reviewOutcome{}, err
			}
			r.run.FinalReviews++
			if err := r.save(); err != nil {
				return reviewOutcome{}, err
			}
			reviewRound := r.run.FinalReviews
			r.report("final review, round %d", state.Round+1)
			l.progress()
			var (
				verdicts []Verdict
				impact   []docs.ImpactDoc
			)
			spent, err := l.spendWindow(func() error {
				var reviewErr error
				verdicts, impact, reviewErr = l.finalReview(
					ctx,
					todo,
					lastVerify,
					verifySkipped,
					reviewRound,
					state,
				)
				return reviewErr
			})
			// Reviewer spend counts toward the final checkpoint, like the worker's.
			state.Spent = state.Spent.Add(spent)
			if err != nil {
				return reviewOutcome{}, err
			}
			if err := l.tickApprovedReviews(change.FinalReviewScope, r.run.Final.Reviewers, verdicts); err != nil {
				return reviewOutcome{}, err
			}
			state.Impact = mergeImpactDocs(state.Impact, impact)
			state.Verdicts = gateVerdicts(verdicts)
			blocking, deferred := r.policy.splitFinalFindings(
				gateFindings(verdicts, highLevel),
				state.Round+1,
			)
			state.Findings = blocking
			state.deferFindings(deferred)
			state.Reviewed, err = l.worktree.Tree()
			if err != nil {
				return reviewOutcome{}, err
			}
			return reviewOutcome{verdicts: verdicts, issues: findingTexts(blocking)}, nil
		},
		approve: func(_ context.Context, _ gate.Result) error {
			return r.approveFinalGate(todo)
		},
		nextRound:  state.nextReviewRound,
		syncStage:  r.syncBase,
		budgetStop: r.finalBudgetStop,
	})
}

// finalVerify runs one final verify attempt. It asks the process cache which
// opted-in checks run fresh this time, runs the gate with that plan, and records
// the outcome so the next attempt can trust this one. Kept separate from
// finalGate so a test can drive the fresh-once flow end to end.
func (r *runner) finalVerify(
	ctx context.Context,
	l *lane,
	commands config.VerifyConfig,
	state *GateState,
) gate.Result {
	attempt := max(1, state.Attempt)
	r.report("final verify, attempt %d", attempt)
	l.progress()
	l.observe(EventVerifyStarted, nil)
	checks := r.finalChecks()
	freshRun, store := checks.plan(ctx, l.worktree.Dir, commands.Checks)
	verification := l.verifyCommands(
		ctx,
		commands,
		fmt.Sprintf("verify-final-a%d.log", attempt),
		l.changedSince(r.run.Base),
		&state.Checks,
		r.finalVerifyEnv(commands.Env),
		store,
		freshRun,
	)
	checks.observe(ctx, l.worktree.Dir, commands.Checks, verification)
	l.observe(EventVerifyDone, func(event *Event) {
		event.Verify = l.cur().Verify
	})
	return verification
}

// acceptFinalFindings moves the final gate's open findings to its follow-ups and
// approves without another reviewer turn. It is the remedy a spent final review
// budget names.
func (r *runner) acceptFinalFindings(todo *change.Todo) error {
	gate := r.run.Gate
	if gate == nil {
		return nil
	}
	accepted := len(gate.Findings)
	if accepted > 0 {
		gate.deferFindings(gate.Findings)
	}
	gate.Findings = nil
	gate.Issues = nil
	r.report("final gate: accepting %d finding(s) as follow-ups", accepted)
	return r.approveFinalGate(todo)
}

// finalBudgetStop words a stop for a spent final review budget. With open
// findings it lists them and names the accept command; without one it returns
// empty so the loop uses its default message.
func (r *runner) finalBudgetStop() string {
	gate := r.run.Gate
	if gate == nil || len(gate.Findings) == 0 {
		return ""
	}
	// Record the stop so a resume can tell this remedy from a verify failure or
	// an interrupted fix. The recorder's stop saves it with the run.
	gate.BudgetSpent = true
	texts := findingTexts(gate.Findings)
	return fmt.Sprintf(
		"max rounds (%d) reached in the final gate with %d open finding(s): %s; "+
			"run `good-vibes implement %s --accept-findings` to accept them as follow-ups and approve the gate",
		r.policy.FinalMaxRounds,
		len(texts),
		strings.Join(texts, "; "),
		r.opts.Slug,
	)
}

// findingTexts returns the issue text of each finding, in order.
func findingTexts(findings []GateFinding) []string {
	texts := make([]string, 0, len(findings))
	for _, finding := range findings {
		texts = append(texts, finding.Text)
	}
	return texts
}

// finalReviewerSystem renders the run-constant system text for one final
// reviewer. It names only fields that never change between rounds, so every turn
// of the agent reads the same bytes and keeps the harness's cached prefix. The
// caller passes the context resolved for the run's current base.
func (l *lane) finalReviewerSystem(number int, role Role, context string) (string, error) {
	return renderPrompt(l.r.prompts.finalReviewerSystem, finalReviewerPrompt{
		Slug:     l.r.opts.Slug,
		Reviewer: role.String(),
		Number:   number,
		Context:  context,
	})
}

// finalDocsSystem renders the run-constant system text for the docs pass.
func (l *lane) finalDocsSystem(role Role) (string, error) {
	return renderPrompt(l.r.prompts.finalDocsSystem, finalDocsPrompt{
		Slug:     l.r.opts.Slug,
		Reviewer: "docs:" + role.String(),
	})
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

// finalVerifySummary is the final verify summary plus any base sync the gate
// resolved, so the final reviewers see the merge in the same line.
func (r *runner) finalVerifySummary(verification gate.Result) string {
	summary := verification.Summary()
	if sync := r.run.Sync; sync != nil && len(sync.Resolved) > 0 {
		summary += "; base sync resolved: " + strings.Join(sync.Resolved, ", ")
	}
	return summary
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
			Path:     verdict.Path,
			Docs:     verdict.Docs,
		})
	}
	return saved
}

// gateFindings saves every finding from the last round with its category and
// reviewer. The high-level doc guard has no reviewer, so it is tagged gate.
func gateFindings(verdicts []Verdict, highLevel []string) []GateFinding {
	findings := make([]GateFinding, 0, len(highLevel)+len(issues(verdicts)))
	for _, issue := range highLevel {
		findings = append(findings, GateFinding{
			Category: findingCategory(issue),
			Reviewer: "gate",
			Text:     issue,
		})
	}
	for _, verdict := range verdicts {
		for _, issue := range verdict.Issues {
			findings = append(findings, GateFinding{
				Category: findingCategory(issue),
				Reviewer: verdict.Reviewer,
				Text:     issue,
			})
		}
	}
	return findings
}

// findingCategory reads the bracketed category the verdict format puts first,
// such as [Correctness]. An absent or empty category is empty, which the gate
// treats as blocking.
func findingCategory(issue string) string {
	issue = strings.TrimSpace(issue)
	if !strings.HasPrefix(issue, "[") {
		return ""
	}
	end := strings.Index(issue, "]")
	if end <= 1 {
		return ""
	}
	return strings.TrimSpace(issue[1:end])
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
// the ticked design into the last checkpoint, then marks the gate approved. The
// gate's saved spend moves into a checkpoint and is cleared in the same save, so
// a resume or a rollup never counts it twice.
func (r *runner) approveFinalGate(todo *change.Todo) error {
	gate := r.run.Gate
	checked, err := r.approvedDocChecks(gate.Impact, gate.Verdicts)
	if err != nil {
		return err
	}
	gate.Checked = checked
	spent := gate.Spent
	if (gate.Verify != "" || gate.Attempt > 1) &&
		!checkpointNamed(r.run.Checkpoints, "final") {
		checkpoint, err := r.lane().checkpoint(checkpointWrite{
			Kind:  kindFinal,
			Todo:  todo,
			Usage: spent,
		})
		if err != nil {
			return err
		}
		r.report("final gate approved (%s)", checkpoint.Name)
	} else {
		// No fix round ran, so no final checkpoint is written. Fold the spend
		// into the last checkpoint the summary re-snapshots, the way a phase
		// folds its review spend.
		r.lane().foldFinalUsage(spent)
		if err := r.foldSummary(); err != nil {
			return err
		}
	}
	gate.Spent = Usage{}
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
	docs := l.promptDocs(l.workerAdapter(), "worker", design.Body, func() string { return l.allHandoffs(todo) })
	final := l.r.policy.FinalVerify
	prompt, err := renderPrompt(l.r.prompts.finalWorker, finalWorkerPrompt{
		Slug:       l.r.opts.Slug,
		Verify:     failure,
		Intent:     intent,
		Good:       good,
		Issues:     issues,
		NotePath:   l.finalFixNotePath(),
		Handoffs:   docs.Handoff,
		Proposal:   docs.Proposal,
		Design:     docs.Design,
		DesignPath: design.Path,
		Checks:     finalChecksSection(final.Checks),
		HandRuns:   l.takeHandRuns(),
	})
	if err != nil {
		return l.recorder().Stop(err.Error())
	}
	return l.workerAttempt(
		ctx,
		prompt,
		fmt.Sprintf("worker-final-a%d.log", attempt),
		fmt.Sprintf("final gate fix, attempt %d", attempt),
		harness.Step{Kind: StepFinalFix},
	)
}

// finalFollowUpContext builds the follow-up context from the tree the last
// review judged. Round 1 has no saved tree, so it gets the zero value.
func (l *lane) finalFollowUpContext(state *GateState, review int) (reviewFollowUp, error) {
	followUp := reviewFollowUp{Active: state != nil && state.Reviewed != "", Round: review, Prior: review - 1}
	if !followUp.Active {
		return followUp, nil
	}
	followUp.Findings = state.Findings
	followUp.Verdicts = gateVerdictPaths(state.Verdicts)
	fixDiff, err := l.worktree.DiffSince(state.Reviewed)
	if err != nil {
		return reviewFollowUp{}, err
	}
	fixPacket, fixLayout, err := l.writeDiffPacket(fixDiff, fmt.Sprintf("final-r%d-fix", review))
	if err != nil {
		return reviewFollowUp{}, err
	}
	followUp.FixDiff = diffViewFor(fixPacket, fixLayout)
	return followUp, nil
}

// ensureFollowUpVerdicts names the review files by round when the saved state
// predates recorded verdict paths, so the follow-up prompt never goes without
// them.
func (l *lane) ensureFollowUpVerdicts(followUp *reviewFollowUp) {
	if !followUp.Active || len(followUp.Verdicts) > 0 || followUp.Prior <= 0 {
		return
	}
	for i := range l.reviewerAdapters() {
		followUp.Verdicts = append(followUp.Verdicts,
			l.runFile(fmt.Sprintf("final-review-r%d-%d.md", followUp.Prior, i+1)))
	}
	if l.r.prompts.finalDocsAsked || l.docsAdapter() != nil {
		followUp.Verdicts = append(followUp.Verdicts,
			l.runFile(fmt.Sprintf("final-docs-r%d.md", followUp.Prior)))
	}
}

// finalReview runs every final reviewer against the whole diff since the run
// base. It does not skip a diff that only touches tests and docs: the whole
// change is what these reviewers judge. Each round gets its own diff packet, so
// a resumed reviewer never reads a later round's files. It returns the impact
// docs this round asked about, so the gate can union them into its record.
func (l *lane) finalReview(
	ctx context.Context,
	todo *change.Todo,
	verification gate.Result,
	verifySkipped bool,
	review int,
	state *GateState,
) ([]Verdict, []docs.ImpactDoc, error) {
	followUp, err := l.finalFollowUpContext(state, review)
	if err != nil {
		return nil, nil, err
	}
	diff, err := l.worktree.DiffSince(l.r.run.Base)
	if err != nil {
		return nil, nil, err
	}
	stem := fmt.Sprintf("final-r%d", review)
	packet, layout, err := l.writeDiffPacket(diff, stem)
	if err != nil {
		return nil, nil, err
	}
	view := diffViewFor(packet, layout)
	rules, err := l.reviewRules(packet.Paths(), layout.Dir)
	if err != nil {
		return nil, nil, err
	}

	design, _, err := l.readDesign()
	if err != nil {
		return nil, nil, err
	}
	context, err := l.reviewContext()
	if err != nil {
		return nil, nil, err
	}
	proposalBody := l.readProposal()
	handoffs := l.allHandoffs(todo)
	docsBase := ""
	if followUp.Active {
		docsBase = state.Reviewed
	}
	docsMap, touchedDocs, impactDocs, err := l.finalDocs(docsBase)
	if err != nil {
		return nil, nil, err
	}
	l.ensureFollowUpVerdicts(&followUp)

	turns := make([]reviewerTurn, 0, len(l.reviewerAdapters()))
	for i, adapter := range l.reviewerAdapters() {
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("final-review-r%d-%d.md", review, i+1)
		path := l.runFile(name)
		_ = os.Remove(path)
		reviewerView, promptPath, promptArchivePath := l.reviewerPromptPaths(stem, i+1, "", view)
		sessionKey := fmt.Sprintf("reviewer-%d-final", i+1)
		// A resumed reviewer conversation already holds the documents and
		// review context. The diff and verify output are new.
		docs := l.promptDocs(adapter, sessionKey, design.Body, func() string { return handoffs })
		reviewContext := ""
		reviewDocsMap := ""
		if docs.Fresh {
			// Final reviewers judge the change against the proposal's goals,
			// so they get it even though the design is present.
			docs.Proposal = proposalBody
			reviewContext = context
			reviewDocsMap = docsMap
		}
		system, err := l.finalReviewerSystem(i+1, role, context)
		if err != nil {
			return nil, nil, l.recorder().Stop(err.Error())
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
			Rules:         rules,
			FollowUp:      followUp,
			DocsMap:       reviewDocsMap,
			TouchedDocs:   touchedDocs,
			ImpactDocs:    impactDocs,
			Verify:        l.r.finalVerifySummary(verification),
			VerifySkipped: verifySkipped,
			Diff:          reviewerView,
			VerdictPath:   path,
		})
		if err != nil {
			return nil, nil, l.recorder().Stop(err.Error())
		}
		if err := fsx.WriteFile(promptPath, []byte(prompt)); err != nil {
			return nil, nil, fmt.Errorf("write final reviewer prompt: %w", err)
		}
		turns = append(turns, reviewerTurn{
			role:              fmt.Sprintf("reviewer-%d", i+1),
			spec:              role,
			adapter:           adapter,
			prompt:            prompt,
			system:            system,
			effort:            roleEffort(role, l.r.policy.FinalEffort),
			step:              harness.Step{Kind: StepFinalReview, Output: path},
			sessionKey:        sessionKey,
			logName:           fmt.Sprintf("final-review-r%d-%d.log", review, i+1),
			touch:             mayTouchNothing(),
			reviewer:          role.String(),
			path:              path,
			archivePath:       filepath.Join(l.r.runs.Dir(l.runID()), name),
			promptPath:        promptPath,
			promptArchivePath: promptArchivePath,
		})
	}
	verdicts, err := l.runReviewers(ctx, turns)
	if err != nil {
		return nil, nil, l.recorder().Stop(err.Error())
	}
	if l.r.prompts.finalDocsAsked {
		verdicts, err = l.reaskDocVerdicts(ctx, verdicts, impactDocs, view, stem, review)
		if err != nil {
			return nil, nil, l.recorder().Stop(err.Error())
		}
	}
	applyDocVerdicts(verdicts, impactDocs, l.r.prompts.finalDocsAsked)
	if l.r.prompts.finalDocsAsked {
		missingDocIssues(verdicts, impactDocs)
	}
	if l.r.policy.DocsPass && (len(impactDocs) > 0 || len(touchedDocs) > 0) {
		docsVerdict, err := l.finalDocsPass(ctx, view, docsMap, touchedDocs, impactDocs, review, followUp)
		if err != nil {
			return nil, nil, l.recorder().Stop(err.Error())
		}
		verdicts = append(verdicts, docsVerdict)
	}
	if followUp.Active {
		verdicts = carryForwardDocVerdicts(verdicts, state.Verdicts, impactDocs)
	}
	return verdicts, impactDocs, nil
}

// gateVerdictPaths lists the verdict files the last round wrote, for the next
// round's prompt.
func gateVerdictPaths(verdicts []GateVerdict) []string {
	paths := make([]string, 0, len(verdicts))
	for _, verdict := range verdicts {
		if verdict.Path != "" {
			paths = append(paths, verdict.Path)
		}
	}
	return paths
}

// carryForwardDocVerdicts keeps the last round's still-true verdict for every
// impact doc the fix did not ask about, so a narrow follow-up round does not
// forget the docs it did not re-read. A stale verdict is not carried: the fix
// either edited that doc, or the previous finding stays open.
func carryForwardDocVerdicts(verdicts []Verdict, previous []GateVerdict, judged []docs.ImpactDoc) []Verdict {
	inRound := make(map[string]bool, len(judged))
	for _, doc := range judged {
		inRound[doc.Rel] = true
	}
	old := make(map[string][]DocVerdict, len(previous))
	for _, verdict := range previous {
		old[verdict.Reviewer] = verdict.Docs
	}
	present := make(map[string]bool, len(verdicts))
	for i := range verdicts {
		present[verdicts[i].Reviewer] = true
		verdicts[i].Docs = append(verdicts[i].Docs, carryDocs(verdicts[i].Docs, old[verdicts[i].Reviewer], inRound)...)
	}
	// A reviewer missing from this round keeps its previous doc verdicts. The
	// docs pass is the usual case: a follow-up whose fix touches no doc or
	// covered code skips it, and its last verdict must still reach the gate's
	// doc record.
	for _, verdict := range previous {
		if present[verdict.Reviewer] {
			continue
		}
		carried := carryDocs(nil, verdict.Docs, inRound)
		if len(carried) == 0 {
			continue
		}
		verdicts = append(verdicts, Verdict{
			Reviewer: verdict.Reviewer,
			Approved: verdict.Approved,
			Docs:     carried,
		})
	}
	return verdicts
}

// carryDocs returns the previous doc verdicts the round did not already cover
// and the fix did not make stale.
func carryDocs(current, previous []DocVerdict, inRound map[string]bool) []DocVerdict {
	have := make(map[string]bool, len(current))
	for _, doc := range current {
		have[doc.Path] = true
	}
	carried := make([]DocVerdict, 0, len(previous))
	for _, doc := range previous {
		if doc.Stale || inRound[doc.Path] || have[doc.Path] {
			continue
		}
		carried = append(carried, doc)
	}
	return carried
}

// finalDocsPass runs the round's one docs-only review. It owns the doc judgment
// the code reviewers used to hold: it reads the impact list, the touched docs,
// the docs map, and the doc rules, then writes final-docs-r<k>.md. A listed doc
// without a verdict gets one re-ask in the same session, as the code reviewer
// doc re-ask does. The verdict joins the round with the label docs:<spec>.
func (l *lane) finalDocsPass(
	ctx context.Context,
	view diffView,
	docsMap string,
	touched []string,
	impact []docs.ImpactDoc,
	review int,
	followUp reviewFollowUp,
) (Verdict, error) {
	role := l.lineup().Reviewers[0]
	reviewer := "docs:" + role.String()
	name := fmt.Sprintf("final-docs-r%d.md", review)
	path := l.runFile(name)
	_ = os.Remove(path)
	stage := fmt.Sprintf("final-docs-r%d", review)
	reviewerView, promptPath, promptArchivePath := l.finalDocsPromptPaths(stage, view)
	adapter := l.docsAdapter()
	if adapter == nil {
		return Verdict{}, errors.New("final docs pass has no adapter")
	}
	l.r.report("final review: docs pass")
	system, err := l.finalDocsSystem(role)
	if err != nil {
		return Verdict{}, err
	}
	// A continuing docs conversation already holds the map; only a fresh one
	// needs it again.
	docs := l.promptDocs(adapter, "docs-final", "", nil)
	docsMapForTurn := ""
	if docs.Fresh {
		docsMapForTurn = docsMap
	}
	prompt, err := renderPrompt(l.r.prompts.finalDocs, finalDocsPrompt{
		Slug:        l.r.opts.Slug,
		Reviewer:    reviewer,
		DocsMap:     docsMapForTurn,
		TouchedDocs: touched,
		ImpactDocs:  impact,
		FollowUp:    followUp,
		Diff:        reviewerView,
		VerdictPath: path,
		Fresh:       docs.Fresh,
	})
	if err != nil {
		return Verdict{}, err
	}
	if err := fsx.WriteFile(promptPath, []byte(prompt)); err != nil {
		return Verdict{}, fmt.Errorf("write final docs prompt: %w", err)
	}
	verdicts, err := l.runReviewers(ctx, []reviewerTurn{{
		role:              "docs",
		spec:              role,
		adapter:           adapter,
		prompt:            prompt,
		system:            system,
		effort:            roleEffort(role, l.r.policy.FinalEffort),
		step:              harness.Step{Kind: StepFinalReview, Output: path},
		sessionKey:        "docs-final",
		logName:           fmt.Sprintf("final-docs-r%d.log", review),
		touch:             mayTouchNothing(),
		reviewer:          reviewer,
		path:              path,
		archivePath:       filepath.Join(l.r.runs.Dir(l.runID()), name),
		promptPath:        promptPath,
		promptArchivePath: promptArchivePath,
	}})
	if err != nil {
		return Verdict{}, err
	}
	if len(verdicts) == 0 {
		return Verdict{}, errors.New("the docs pass wrote no verdict")
	}
	verdict := verdicts[0]
	if missing := missingImpactDocs(verdict.Docs, impact); len(missing) > 0 {
		verdict, err = l.reaskFinalDocs(ctx, verdict, missing, view, review)
		if err != nil {
			return Verdict{}, err
		}
	}
	pass := []Verdict{verdict}
	applyDocVerdicts(pass, impact, true)
	if len(impact) > 0 {
		missingDocIssues(pass, impact)
	}
	return pass[0], nil
}

// finalDocsPromptPaths names the saved prompt for the docs pass. It mirrors
// reviewerPromptPaths, which expects a numbered reviewer.
func (l *lane) finalDocsPromptPaths(stage string, view diffView) (diffView, string, string) {
	name := stage + ".prompt.md"
	path := l.runFile(name)
	_ = os.Remove(path)
	view.PromptPath = path
	return view, path, filepath.Join(l.r.runs.Dir(l.runID()), name)
}

// reaskFinalDocs asks the docs pass once for the listed docs it left without a
// readable verdict. It resumes the docs pass session and keeps only the docs
// from the re-ask file, so the re-ask cannot change the pass's other findings.
func (l *lane) reaskFinalDocs(
	ctx context.Context,
	verdict Verdict,
	missing []docs.ImpactDoc,
	view diffView,
	review int,
) (Verdict, error) {
	name := fmt.Sprintf("final-docs-r%d-docs.md", review)
	path := l.runFile(name)
	_ = os.Remove(path)
	stage := fmt.Sprintf("final-docs-r%d-docs", review)
	reviewerView, promptPath, promptArchivePath := l.finalDocsPromptPaths(stage, view)
	l.r.report("final review: docs pass left %d doc(s) without a verdict; asking again", len(missing))
	system, err := l.finalDocsSystem(l.lineup().Reviewers[0])
	if err != nil {
		return Verdict{}, err
	}
	prompt, err := renderPrompt(l.r.prompts.finalReviewerDocs, finalReviewerDocsPrompt{
		Slug:        l.r.opts.Slug,
		Reviewer:    verdict.Reviewer,
		Number:      0,
		MissingDocs: missing,
		Diff:        reviewerView,
		OutputPath:  path,
	})
	if err != nil {
		return Verdict{}, err
	}
	if err := fsx.WriteFile(promptPath, []byte(prompt)); err != nil {
		return Verdict{}, fmt.Errorf("write final docs re-ask prompt: %w", err)
	}
	answers, err := l.runReviewers(ctx, []reviewerTurn{{
		role:              "docs",
		spec:              l.lineup().Reviewers[0],
		adapter:           l.docsAdapter(),
		prompt:            prompt,
		system:            system,
		effort:            roleEffort(l.lineup().Reviewers[0], l.r.policy.FinalEffort),
		step:              harness.Step{Kind: StepFinalReview, Output: path},
		sessionKey:        "docs-final",
		logName:           fmt.Sprintf("final-docs-r%d-docs.log", review),
		touch:             mayTouchNothing(),
		reviewer:          verdict.Reviewer,
		path:              path,
		archivePath:       filepath.Join(l.r.runs.Dir(l.runID()), name),
		promptPath:        promptPath,
		promptArchivePath: promptArchivePath,
		docsOnly:          true,
	}})
	if err != nil {
		return Verdict{}, err
	}
	if len(answers) > 0 {
		verdict.Docs = append(verdict.Docs, answers[0].Docs...)
	}
	return verdict, nil
}

// reaskDocVerdicts runs one doc re-ask turn for each reviewer that left listed
// docs without a readable verdict. The turn resumes the reviewer's own session
// and writes a separate final-review-r<k>-N-docs.md, so it cannot change the
// reviewer's approve or changes answer; the binary merges only its doc verdicts
// in. It reads the same diff packet as the final review it follows. A reviewer
// gets at most one re-ask per round: a doc still missing after it becomes one
// issue in missingDocIssues.
func (l *lane) reaskDocVerdicts(
	ctx context.Context,
	verdicts []Verdict,
	impact []docs.ImpactDoc,
	view diffView,
	stem string,
	review int,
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
		name := fmt.Sprintf("final-review-r%d-%d-docs.md", review, i+1)
		path := l.runFile(name)
		_ = os.Remove(path)
		reviewerView, promptPath, promptArchivePath := l.reviewerPromptPaths(stem, i+1, "-docs", view)
		l.r.report(
			"final review: reviewer %d left %d doc(s) without a verdict; asking again",
			i+1,
			len(missing),
		)
		context, err := l.reviewContext()
		if err != nil {
			return nil, err
		}
		system, err := l.finalReviewerSystem(i+1, role, context)
		if err != nil {
			return nil, err
		}
		prompt, err := renderPrompt(l.r.prompts.finalReviewerDocs, finalReviewerDocsPrompt{
			Slug:        l.r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			MissingDocs: missing,
			Diff:        reviewerView,
			OutputPath:  path,
		})
		if err != nil {
			return nil, err
		}
		if err := fsx.WriteFile(promptPath, []byte(prompt)); err != nil {
			return nil, fmt.Errorf("write final reviewer docs prompt: %w", err)
		}
		turns = append(turns, reviewerTurn{
			role:              fmt.Sprintf("reviewer-%d", i+1),
			spec:              role,
			agent:             i + 1,
			adapter:           l.reviewerAdapters()[i],
			prompt:            prompt,
			system:            system,
			effort:            roleEffort(role, l.r.policy.FinalEffort),
			step:              harness.Step{Kind: StepFinalReview, Output: path},
			sessionKey:        fmt.Sprintf("reviewer-%d-final", i+1),
			logName:           fmt.Sprintf("final-review-r%d-%d-docs.log", review, i+1),
			touch:             mayTouchNothing(),
			reviewer:          role.String(),
			path:              path,
			archivePath:       filepath.Join(l.r.runs.Dir(l.runID()), name),
			promptPath:        promptPath,
			promptArchivePath: promptArchivePath,
			docsOnly:          true,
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

// finalDocs returns the docs map, the docs paths the diff touches, and the
// docs whose coverage the diff hit without editing them. base is the tree to
// compare from: empty means the run base, while a follow-up round passes the
// reviewed tree so the docs pass sees only the fix. The map and impact list come
// from a fresh scan of the worktree, so a run that forgot `docs index` still
// gives reviewers the true map. A failed scan costs both, not the run: docs
// context is advice.
func (l *lane) finalDocs(base string) (string, []string, []docs.ImpactDoc, error) {
	from := l.r.run.Base
	if base != "" {
		from = base
	}
	changed, err := l.worktree.ChangedSince(from)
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
