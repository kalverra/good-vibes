package orchestrate

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kalverra/good-vibes/internal/change"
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
		return r.stop(fmt.Sprintf("group %q has no saved integration problem", group.Name))
	}
	worktree, err := r.repo.EnsureWorktree(saved.Worktree, saved.Branch, r.run.Group.Base)
	if err != nil {
		return err
	}
	totals, err := r.integrateGroup(ctx, group)
	if err != nil {
		return err
	}
	if err := r.tickPhase(phase); err != nil {
		return err
	}
	if err := r.saveIntegrationCheckpoint(
		group,
		phase,
		todo,
		addTotals(totals, laneTotals(saved)),
	); err != nil {
		return err
	}
	r.run.Nits = append(r.run.Nits, saved.Nits...)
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
	totals taskUsageTotals,
) error {
	name := integrationCheckpointName(r.run.Checkpoints, group.Name)
	message := fmt.Sprintf("Integrate group %q", group.Name)
	if err := r.saveCheckpoint(name, message, phase, todo, totals); err != nil {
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

// addTotals sums two usage windows.
func addTotals(a, b taskUsageTotals) taskUsageTotals {
	return taskUsageTotals{
		duration:        a.duration + b.duration,
		costUSD:         a.costUSD + b.costUSD,
		hasCost:         a.hasCost || b.hasCost,
		inputTokens:     a.inputTokens + b.inputTokens,
		outputTokens:    a.outputTokens + b.outputTokens,
		cacheReadTokens: a.cacheReadTokens + b.cacheReadTokens,
		roles:           mergeRoles(a.roles, b.roles),
	}
}

// setIntegrationProblem saves what the next integration round must fix.
func (r *runner) setIntegrationProblem(problem IntegrationProblem) error {
	r.run.Group.Integrating = true
	r.run.Group.Problem = &problem
	return r.save()
}

// clearIntegrationProblem marks the group's integration finished.
func (r *runner) clearIntegrationProblem() error {
	r.run.Group.Integrating = false
	r.run.Group.Problem = nil
	// The next problem in this group gets its own round budget and a fresh
	// team conversation.
	r.run.Group.Round = 0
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
	roles := planned.Roles(r.roles.MaxRounds)
	if roles.Equal(r.roles) {
		return nil
	}
	r.clearRoleSessions()
	r.roles = roles
	r.run.Roles = &roles
	if err := r.resolveAdapters(r.opts.Config); err != nil {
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
		verification := r.lane().runVerify(ctx, 0, reviewScopePhase)
		if verification.Passed {
			return nil
		}
		r.report("combined verify failed: %s", verification.Failed)
		if err := r.setIntegrationProblem(IntegrationProblem{
			Verify: verification.Output,
		}); err != nil {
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

// integrateGroup runs worker, verify, and reviewer turns in the run worktree
// until the combined tree passes or the round budget runs out.
func (r *runner) integrateGroup(
	ctx context.Context,
	group change.Group,
) (taskUsageTotals, error) {
	l := r.lane()
	last := group.Phases[len(group.Phases)-1]
	if err := r.useLastGroupLineup(group); err != nil {
		return taskUsageTotals{}, err
	}
	if r.run.Group.Round == 0 {
		// A new integration starts a fresh team conversation. A resumed one
		// keeps its worker and reviewer sessions.
		r.clearRoleSessions()
		if err := r.save(); err != nil {
			return taskUsageTotals{}, err
		}
	}
	label := integrationLabel(group)
	for {
		if err := ctx.Err(); err != nil {
			return taskUsageTotals{}, l.stopContext(ctx)
		}
		if r.run.Group.Round >= l.maxRounds() {
			return taskUsageTotals{}, l.stop(fmt.Sprintf(
				"max rounds (%d) reached integrating group %q",
				l.maxRounds(),
				group.Name,
			))
		}
		r.run.Group.Round++
		r.run.Round = r.run.Group.Round
		round := r.run.Group.Round
		if err := r.save(); err != nil {
			return taskUsageTotals{}, err
		}
		r.report("integration round %d: group %q", round, group.Name)
		l.progress()

		design, _, err := l.readDesign()
		if err != nil {
			return taskUsageTotals{}, err
		}
		// A resumed worker conversation already holds these documents.
		proposal, designText, handoffs := l.readProposal(), design.Body, r.groupHandoffs(group)
		if l.cur().Sessions["worker"] != "" {
			proposal, designText, handoffs = "", "", ""
		}
		feedback := ""
		if round > 1 {
			feedback = l.feedback()
		}
		prompt, err := renderPrompt(r.prompts.integration, integrationPrompt{
			Slug:           r.opts.Slug,
			Group:          group,
			Phase:          last,
			Conflicts:      r.run.Group.Problem.Conflicts,
			Verify:         r.run.Group.Problem.Verify,
			Feedback:       feedback,
			Handoffs:       handoffs,
			Proposal:       proposal,
			Design:         designText,
			DesignPath:     design.Path,
			VerifyCommands: r.opts.Config.Implement.Verify,
		})
		if err != nil {
			return taskUsageTotals{}, l.stop(err.Error())
		}

		l.beginTask()
		if err := l.workerAttempt(
			ctx,
			prompt,
			fmt.Sprintf("integration-%s-r%d.log", refToken(group.Name), round),
			fmt.Sprintf("integration round %d", round),
			design.Body,
		); err != nil {
			l.clearTask()
			return taskUsageTotals{}, err
		}

		l.verifyName = fmt.Sprintf("verify-integrate-%s-r%d.log", refToken(group.Name), round)
		verification := l.verifyAttempt(ctx, 0, reviewScopePhase)
		l.verifyName = ""
		if !verification.Passed {
			l.r.report("integration verify failed: %s", verification.Failed)
			l.clearTask()
			l.failAttempt(label, verification, nil)
			if err := r.save(); err != nil {
				return taskUsageTotals{}, err
			}
			continue
		}

		verdicts, err := l.review(
			ctx,
			integrationTask(group),
			0,
			verification,
			l.lastCheckpointBase(),
			reviewScopeTask,
		)
		if err != nil {
			l.clearTask()
			return taskUsageTotals{}, err
		}
		if len(blockers(verdicts)) > 0 {
			l.r.report("%d integration blocker(s); sending it back", len(blockers(verdicts)))
			l.clearTask()
			l.failAttempt(label, verification, verdicts)
			if err := r.save(); err != nil {
				return taskUsageTotals{}, err
			}
			continue
		}

		totals := l.taskTotals()
		l.clearTask()
		_ = os.Remove(filepath.Join(l.r.runs.Dir(l.runID()), l.feedbackName()))
		l.r.refreshPlan(design.Body)
		if err := r.save(); err != nil {
			return taskUsageTotals{}, err
		}
		l.observe(EventApproved, func(event *Event) {
			event.Detail = fmt.Sprintf("integration round %d", round)
			event.Blockers = 0
		})
		return totals, nil
	}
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

// groupHandoffs joins the handoffs the group's phases produced. Landed phases
// keep theirs in the run worktree; an unlanded lane keeps its own.
func (r *runner) groupHandoffs(group change.Group) string {
	var parts []string
	for index, phase := range group.Phases {
		body := r.phaseHandoff(index, phase)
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
		r.changes.Dir(r.opts.Slug),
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
