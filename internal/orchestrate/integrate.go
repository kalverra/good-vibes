package orchestrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/harness"
)

// finishConflictIntegration resolves a lane's merge conflict, ticks the lane's
// tasks, and records the integration checkpoint for the phase. It is the
// resume point after an integration round stops.
func (r *runner) finishConflictIntegration(
	ctx context.Context,
	todo *change.Todo,
	group change.Group,
	index int,
	phase change.Phase,
) error {
	r.mu.Lock()
	saved := cloneLaneState(r.run.Group.Lanes[index])
	r.mu.Unlock()
	if r.run.Group.Problem == nil {
		return r.runRecorder().Stop(fmt.Sprintf("group %q has no saved integration problem", group.Name))
	}
	worktree, err := r.repo.EnsureWorktree(saved.Worktree, saved.Branch, r.run.Group.Base)
	if err != nil {
		return err
	}
	designPath := filepath.ToSlash(filepath.Join(
		r.opts.Config.Change.Dir,
		r.opts.Slug,
		change.DesignFile,
	))
	laneRev := saved.Branch
	if len(saved.Checkpoints) > 0 {
		if c := saved.Checkpoints[len(saved.Checkpoints)-1].Commit; c != "" {
			laneRev = c
		}
	}
	laneBody := ""
	if data, readErr := r.repo.FileAt(laneRev, designPath); readErr == nil {
		laneBody = string(data)
	}
	totals, err := r.integrateGroup(ctx, group)
	if err != nil {
		return err
	}
	if err := r.tickPhase(phase, laneBody); err != nil {
		return err
	}
	if err := r.saveIntegrationCheckpoint(
		group,
		phase,
		todo,
		totals.Add(saved.Usage()),
	); err != nil {
		return err
	}
	r.run.Group.Landed = index + 1
	if err := r.clearIntegrationProblem(); err != nil {
		return err
	}
	return worktree.Remove(true)
}

// saveIntegrationCheckpoint records an approved integration round under
// integrate-<group>, filed under the phase the fix belongs to.
func (r *runner) saveIntegrationCheckpoint(
	group change.Group,
	phase change.Phase,
	todo *change.Todo,
	totals Usage,
) error {
	name := integrationCheckpointName(r.run.Checkpoints, group.Name)
	message := fmt.Sprintf("Integrate group %q", group.Name)
	l := r.lane()
	commitSubject, commitBody := change.ParseCommitNote(l.readNote(l.integrateNotePath(group.Name)))
	if err := r.saveCheckpoint(name, message, commitSubject, commitBody, phase, todo, totals); err != nil {
		return err
	}
	r.report("integrated group %q (%s)", group.Name, name)
	return nil
}

// integrationCheckpointName returns integrate-<group>, with a numeric suffix
// when the group already has one from an earlier approved round.
func integrationCheckpointName(checkpoints []Checkpoint, group string) string {
	base := "integrate-" + refToken(group)
	if base == "integrate-" {
		base = "integrate-group"
	}
	name := base
	for suffix := 2; checkpointNamed(checkpoints, name); suffix++ {
		name = fmt.Sprintf("%s-%d", base, suffix)
	}
	return name
}

// checkpointNamed reports whether a checkpoint already uses a name.
func checkpointNamed(checkpoints []Checkpoint, name string) bool {
	for _, checkpoint := range checkpoints {
		if checkpoint.Name == name {
			return true
		}
	}
	return false
}

// setConflictProblem saves a merge conflict for the next integration turn and
// spends an integration round on it.
func (r *runner) setConflictProblem(conflicts []string) error {
	r.run.Group.nextReviewRound()
	r.run.Group.Integrating = true
	r.run.Group.Problem = &IntegrationProblem{Conflicts: conflicts}
	r.lane().clearRoleSessions()
	return r.save()
}

// setVerifyProblem saves a failed combined verify for the next integration turn
// and spends a gate attempt on it.
func (r *runner) setVerifyProblem(verification gate.Result) error {
	r.run.Group.nextGateAttempt(verification)
	r.run.Group.Integrating = true
	r.run.Group.Problem = &IntegrationProblem{Verify: verification.Feedback(0)}
	r.lane().clearRoleSessions()
	return r.save()
}

// clearIntegrationProblem marks the group's integration finished.
func (r *runner) clearIntegrationProblem() error {
	r.run.Group.Integrating = false
	r.run.Group.Problem = nil
	// The next problem in this group gets its own budgets and a fresh team
	// conversation.
	r.run.Group.Round = 0
	r.run.Group.Budgets = Budgets{}
	return r.save()
}

// useLastGroupLineup switches the run worktree to the group's last phase
// lineup, which owns a group's integration turns.
func (r *runner) useLastGroupLineup(group change.Group) error {
	last := group.Phases[len(group.Phases)-1]
	planned, ok := FindLineup(r.run.Roster, last.Number)
	if !ok {
		return nil
	}
	roles := planned.Roles(r.lane().maxRounds())
	if roles.Equal(r.lane().lineup()) {
		return r.adoptLineup(r.lane(), roles, false)
	}
	r.run.Roles = &roles
	if err := r.lane().useRoles(roles); err != nil {
		return err
	}
	return r.save()
}

// integrateCombinedTree verifies the landed group and, when it fails, runs an
// integration round. A resume that stopped in a combined verify integration
// continues it instead of verifying again.
func (r *runner) integrateCombinedTree(
	ctx context.Context,
	todo *change.Todo,
	group change.Group,
	last change.Phase,
) error {
	if !r.run.Group.Integrating {
		l := r.lane()
		verification := l.runVerify(
			ctx,
			verifyLogName(l.cur().Phase, 0, l.cur().Attempt, reviewScopePhase),
			l.changedSince(r.run.Group.Base),
		)
		if verification.Passed() {
			return nil
		}
		r.report("combined verify failed: %s", strings.Join(verification.FailedNames(), ", "))
		if err := r.setVerifyProblem(verification); err != nil {
			return err
		}
	}
	totals, err := r.integrateGroup(ctx, group)
	if err != nil {
		return err
	}
	if err := r.saveIntegrationCheckpoint(group, last, todo, totals); err != nil {
		return err
	}
	return r.clearIntegrationProblem()
}

// clearTaskFeedback clears the lane's in-flight usage window before forwarding
// gate failures or reviewer issues to the underlying sink.
type clearTaskFeedback struct {
	feedbackSink
	l *lane
}

func (f *clearTaskFeedback) verifyFailed(label string, v gate.Result, repeated bool) {
	f.l.clearTask()
	f.feedbackSink.verifyFailed(label, v, repeated)
}

func (f *clearTaskFeedback) issues(label string, v gate.Result, outcome reviewOutcome) {
	f.l.clearTask()
	f.feedbackSink.issues(label, v, outcome)
}

// integrationScope is one integration round's inputs. A lane landing and a
// base sync both call integrateTree; only the prompt context and budgets
// differ.
type integrationScope struct {
	// label names the scope in reports and feedback, such as `group "api"` or
	// `the base sync`.
	label     string
	roundsMsg string
	// round and budgets are the scope's saved counters.
	round   *int
	budgets *Budgets
	// maxFails is the verify-failure budget for this round.
	maxFails int
	// nextRound spends one round on a reviewer rejection.
	nextRound func()
	// diffBase is the commit verify compares changed files against.
	diffBase string
	// problem is the conflict or verify failure the first turn fixes.
	problem IntegrationProblem
	// prompt is the turn's context. Each attempt fills in the problem,
	// feedback, and documents.
	prompt integrationPrompt
	// handoffs returns the forward-looking handoff sections for a fresh turn.
	handoffs func() string
	// step is the harness step the worker turn runs under.
	step harness.Step
	// logName keys the worker and verify log files.
	logName string
	// review says whether an approved verify gets an integration reviewer turn.
	review bool
	// feedbackLabel names the scope in the feedback file header.
	feedbackLabel string
	// reviewTask is the reviewer's task label for a one-turn review.
	reviewTask change.Task
}

// integrateGroup runs worker, verify, and reviewer turns in the run worktree
// until the combined tree passes or the round budget runs out.
func (r *runner) integrateGroup(
	ctx context.Context,
	group change.Group,
) (Usage, error) {
	l := r.lane()
	last := group.Phases[len(group.Phases)-1]
	if err := r.useLastGroupLineup(group); err != nil {
		return Usage{}, err
	}
	if r.run.Group.Problem == nil {
		return Usage{}, r.runRecorder().Stop(fmt.Sprintf(
			"group %q has no saved integration problem",
			group.Name,
		))
	}
	return r.integrateTree(ctx, integrationScope{
		label:     fmt.Sprintf("group %q", group.Name),
		roundsMsg: fmt.Sprintf("integrating group %q", group.Name),
		round:     &r.run.Group.Round,
		budgets:   &r.run.Group.Budgets,
		maxFails:  r.policy.MaxVerifyFails,
		nextRound: r.run.Group.nextReviewRound,
		diffBase:  r.run.Group.Base,
		problem:   *r.run.Group.Problem,
		prompt: integrationPrompt{
			Slug:     r.opts.Slug,
			Group:    group,
			Phase:    last,
			NotePath: l.integrateNotePath(group.Name),
		},
		handoffs:      func() string { return r.groupHandoffs(group) },
		step:          harness.Step{Kind: StepIntegrate, Phase: last.Number},
		logName:       refToken(group.Name),
		review:        true,
		feedbackLabel: integrationLabel(group),
		reviewTask:    integrationTask(group),
	})
}

// integrateTree runs worker, verify, and reviewer turns in the run worktree
// until the scope's tree passes or the round budget runs out.
func (r *runner) integrateTree(ctx context.Context, scope integrationScope) (Usage, error) {
	l := r.lane()

	var reviewFn func(ctx context.Context, v gate.Result) (reviewOutcome, error)
	// Under change cadence the final review covers the merged work, so the
	// integration round skips its own reviewer turn.
	if scope.review && l.cadence() != config.CadenceChange {
		reviewFn = func(ctx context.Context, v gate.Result) (reviewOutcome, error) {
			verdicts, err := l.review(
				ctx,
				scope.reviewTask,
				0,
				v,
				l.lastCheckpointBase(),
				reviewScopeTask,
			)
			if err != nil {
				l.clearTask()
				return reviewOutcome{}, err
			}
			return reviewOutcome{verdicts: verdicts, issues: issues(verdicts)}, nil
		}
	}

	var totals Usage
	err := runRounds(ctx, l, roundSpec{
		label:     scope.label,
		roundsMsg: scope.roundsMsg,
		round:     scope.round,
		maxRounds: l.maxRounds(),
		budgets:   scope.budgets,
		maxFails:  scope.maxFails,
		stage:     &localStage{stage: stageWork},
		feedback: &clearTaskFeedback{
			feedbackSink: &fileFeedback{l: l, label: scope.feedbackLabel},
			l:            l,
		},
		save: r.save,
		msgs: roundMessages{
			verifyFailed: "integration verify failed",
			issues:       "%d integration issue(s); sending it back",
		},
		begin: func() error {
			r.run.Round = *scope.round
			return r.save()
		},
		work: func(ctx context.Context) error {
			round := *scope.round
			attempt := scope.budgets.Attempt
			r.report("integration round %d, attempt %d: %s", round, attempt, scope.label)
			l.progress()

			design, _, err := l.readDesign()
			if err != nil {
				return err
			}
			docs := l.promptDocs("worker", design.Body, scope.handoffs)
			feedback := ""
			if attempt > 1 {
				feedback = l.feedback()
			}
			prompt := scope.prompt
			prompt.Conflicts = scope.problem.Conflicts
			prompt.Verify = scope.problem.Verify
			prompt.Feedback = feedback
			prompt.Handoffs = docs.Handoff
			prompt.Proposal = docs.Proposal
			prompt.Design = docs.Design
			prompt.DesignPath = design.Path
			prompt.Checks = checksSection(
				r.opts.Config.Implement.Verify.Checks,
				scope.problem.Verify != "" || l.lastGateFailed(),
			)
			rendered, err := renderPrompt(r.prompts.integration, prompt)
			if err != nil {
				return l.recorder().Stop(err.Error())
			}

			l.beginTask()
			if err := l.workerAttempt(
				ctx,
				rendered,
				fmt.Sprintf("integration-%s-a%d.log", scope.logName, attempt),
				fmt.Sprintf("integration attempt %d", attempt),
				design.Body,
				scope.step,
			); err != nil {
				l.clearTask()
				return err
			}
			return nil
		},
		verify: func(ctx context.Context) gate.Result {
			return l.verifyAttempt(
				ctx,
				fmt.Sprintf("verify-integrate-%s-a%d.log", scope.logName, scope.budgets.Attempt),
				l.changedSince(scope.diffBase),
			)
		},
		review: reviewFn,
		approve: func(_ context.Context, _ gate.Result) error {
			totals = l.closeWindow()
			if err := r.save(); err != nil {
				return err
			}
			l.observe(EventApproved, func(event *Event) {
				event.Detail = fmt.Sprintf("integration round %d", *scope.round)
				event.Issues = 0
			})
			return nil
		},
		nextRound: scope.nextRound,
	})
	if err != nil {
		return Usage{}, err
	}
	return totals, nil
}

// integrationLabel names a group in feedback and logs.
func integrationLabel(group change.Group) string {
	return fmt.Sprintf("integration of group %q", group.Name)
}

// integrationTask is the reviewer's task label for an integration round.
func integrationTask(group change.Group) change.Task {
	return change.Task{Text: fmt.Sprintf(
		"Integrate group %q: phases %s",
		group.Name,
		groupPhaseNames(group),
	)}
}

// groupPhaseNames names every phase in a group.
func groupPhaseNames(group change.Group) string {
	names := make([]string, 0, len(group.Phases))
	for _, phase := range group.Phases {
		names = append(names, fmt.Sprintf("%d (%s)", phase.Number, displayPhaseName(phase)))
	}
	return strings.Join(names, ", ")
}

// groupHandoffs joins the forward-looking sections of the handoffs the group's
// phases produced. Landed phases keep theirs in the run worktree; an unlanded
// lane keeps its own.
func (r *runner) groupHandoffs(group change.Group) string {
	var parts []string
	for index, phase := range group.Phases {
		body := change.ForwardHandoff(r.phaseHandoff(index, phase))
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

// phaseHandoff reads one phase handoff from the run or lane worktree.
func (r *runner) phaseHandoff(index int, phase change.Phase) string {
	name := fmt.Sprintf("phase-%d.md", phase.Number)
	path := filepath.Join(
		r.lane().changes.Dir(r.opts.Slug),
		change.HandoffsDir,
		name,
	)
	if body := readHandoffFile(path); body != "" {
		return body
	}
	if r.run.Group == nil || index >= len(r.run.Group.Lanes) {
		return ""
	}
	lane := r.run.Group.Lanes[index]
	laneChanges := change.NewStore(filepath.Join(lane.Worktree, r.opts.Config.Change.Dir))
	return readHandoffFile(filepath.Join(
		laneChanges.Dir(r.opts.Slug),
		change.HandoffsDir,
		name,
	))
}

// readHandoffFile returns a handoff body, or "" when it is missing.
func readHandoffFile(path string) string {
	content, err := os.ReadFile(path) //nolint:gosec // worktree path
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(content))
}
