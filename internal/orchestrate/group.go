package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// errLaneHalted reports a lane that stopped because a sibling stopped the run.
// The sibling's error carries the reason the run stops with.
var errLaneHalted = errors.New("lane halted")

// teams is how many lanes a group may run at once. One means no parallelism.
func (r *runner) teams() int {
	return max(1, r.opts.Config.Implement.Teams)
}

// groupStartingAt returns the group whose first phase is number.
func groupStartingAt(todo *change.Todo, number int) (change.Group, bool) {
	for _, group := range todo.Groups() {
		if len(group.Phases) > 0 && group.Phases[0].Number == number {
			return group, true
		}
	}
	return change.Group{}, false
}

// findGroup returns the group called name.
func findGroup(todo *change.Todo, name string) (change.Group, bool) {
	for _, group := range todo.Groups() {
		if group.Name == name {
			return group, true
		}
	}
	return change.Group{}, false
}

// siblingPhases returns the other phases in the group that holds phase. A
// worker in a lane may not touch their tasks.
func siblingPhases(todo *change.Todo, phase change.Phase) []change.Phase {
	if phase.Group == "" {
		return nil
	}
	group, ok := findGroup(todo, phase.Group)
	if !ok {
		return nil
	}
	siblings := make([]change.Phase, 0, len(group.Phases))
	for _, candidate := range group.Phases {
		if candidate.Number != phase.Number {
			siblings = append(siblings, candidate)
		}
	}
	return siblings
}

// firstOpenTask returns the first unfinished task in a phase. A phase with no
// open task reports one past the end, which makes the lane finish immediately.
func firstOpenTask(phase change.Phase) (int, string) {
	for i, task := range phase.Tasks {
		if !task.Done {
			return i + 1, change.NormalizeTaskText(task.Text)
		}
	}
	return len(phase.Tasks) + 1, ""
}

// runGroup starts or resumes a group and runs its phases in lanes. It reports
// whether the group was the last work in the run.
func (r *runner) runGroup(
	ctx context.Context,
	todo *change.Todo,
	group change.Group,
) (bool, error) {
	if len(group.Phases) < 2 {
		return false, r.stop(fmt.Sprintf("parallel group %q needs at least two phases", group.Name))
	}
	if err := r.repo.CheckMergeTreeSupport(); err != nil {
		return false, r.stop(err.Error())
	}
	if r.run.Group == nil {
		if err := r.startGroupState(ctx, group); err != nil {
			return false, err
		}
	}
	lanes, err := r.prepareLanes(group)
	if err != nil {
		return false, err
	}
	if err := r.runLanes(ctx, lanes); err != nil {
		return false, err
	}
	return r.landGroup(ctx, todo, group)
}

// startGroupState records the group and its lane positions before any lane
// starts, so a crash between lanes can resume.
func (r *runner) startGroupState(ctx context.Context, group change.Group) error {
	if err := r.pickGroupLineups(ctx, group); err != nil {
		return err
	}
	// Lanes branch from a snapshot of the run worktree, not from the run's
	// base commit. The change folder can be uncommitted on the main tree, and
	// only the run worktree holds it before the first checkpoint.
	base, err := r.worktree.Snapshot(
		fmt.Sprintf("refs/good-vibes/%s/group-%s-base", r.opts.Slug, refToken(group.Name)),
		fmt.Sprintf("Base of parallel group %q", group.Name),
	)
	if err != nil {
		return fmt.Errorf("snapshot group base: %w", err)
	}
	state := &GroupState{Name: group.Name, Base: base.Commit}
	for _, phase := range group.Phases {
		task, text := firstOpenTask(phase)
		name := fmt.Sprintf("%s-p%d", r.opts.Slug, phase.Number)
		state.Lanes = append(state.Lanes, LaneState{
			Phase:    phase.Number,
			Task:     task,
			Round:    1,
			TaskText: text,
			Status:   LanePending,
			Branch:   fmt.Sprintf("%s-p%d", r.run.Branch, phase.Number),
			Worktree: filepath.Join(r.opts.ProjectDir, ".good-vibes", "worktrees", name),
			Sessions: map[string]string{},
		})
	}
	r.run.Group = state
	if err := r.save(); err != nil {
		return err
	}
	// A fresh group starts from clean lane worktrees and branches. A stale
	// lane from an abandoned attempt would otherwise resume old work.
	if err := r.repo.RemoveLaneWorktrees(r.run.Worktree, r.run.Branch); err != nil {
		return err
	}
	names := make([]string, 0, len(group.Phases))
	for _, phase := range group.Phases {
		names = append(names, fmt.Sprintf("%d (%s)", phase.Number, displayPhaseName(phase)))
	}
	r.report("parallel group %q: phases %s, up to %d teams", group.Name, joinPhrases(names), r.teams())
	return nil
}

// pickGroupLineups chooses every phase's lineup before any lane starts, so no
// picker opens while lanes run. The choices are saved in the roster.
func (r *runner) pickGroupLineups(ctx context.Context, group change.Group) error {
	for _, phase := range group.Phases {
		current := r.currentRoles()
		if planned, ok := FindLineup(r.run.Roster, phase.Number); ok {
			current = planned.Roles(r.roles.MaxRounds)
		}
		if r.opts.SelectRoles != nil {
			picked, err := r.opts.SelectRoles(ctx, RoleRequest{
				Change:    r.opts.Slug,
				Mode:      r.run.Profile,
				Phase:     phase.Number,
				PhaseName: phase.Name,
				MaxRounds: r.roles.MaxRounds,
				Current:   current,
			})
			if err != nil {
				return err
			}
			if picked != nil {
				current = *picked
				current.Reviewers = append([]Role(nil), picked.Reviewers...)
			}
		}
		// The run settings own the round budget, not a picker.
		current.MaxRounds = r.roles.MaxRounds
		if err := current.Validate(); err != nil {
			return fmt.Errorf("phase %d roles: %w", phase.Number, err)
		}
		r.run.Roster = SetLineup(r.run.Roster, current.ForPhase(phase.Number, phase.Name))
	}
	return nil
}

// prepareLanes creates a lane for every phase that still has work. Lanes that
// finished before a stop keep their worktree and are skipped.
func (r *runner) prepareLanes(group change.Group) ([]*lane, error) {
	phases := make(map[int]change.Phase, len(group.Phases))
	for _, phase := range group.Phases {
		phases[phase.Number] = phase
	}
	lanes := make([]*lane, 0, len(r.run.Group.Lanes))
	for index := range r.run.Group.Lanes {
		saved := cloneLaneState(r.run.Group.Lanes[index])
		phase, ok := phases[saved.Phase]
		if !ok {
			return nil, r.stop(fmt.Sprintf("lane phase %d is no longer in group %q", saved.Phase, group.Name))
		}
		if saved.Status == LaneDone {
			continue
		}
		if r.opts.Resume {
			// A resume gets a fresh round budget, like the sequential loop.
			saved.Round = 1
		}
		if saved.Sessions == nil {
			saved.Sessions = map[string]string{}
		}
		saved.Status = LaneRunning
		worktree, err := r.repo.EnsureWorktree(saved.Worktree, saved.Branch, r.run.Group.Base)
		if err != nil {
			return nil, err
		}
		if err := fsx.MkdirAll(filepath.Join(worktree.Dir, ".good-vibes", "runs", r.run.ID)); err != nil {
			return nil, fmt.Errorf("create lane run folder: %w", err)
		}
		roles := r.roles
		if planned, ok := FindLineup(r.run.Roster, phase.Number); ok {
			roles = planned.Roles(r.roles.MaxRounds)
		}
		l := &lane{
			r:          r,
			state:      &saved,
			groupIndex: index,
			worktree:   worktree,
			changes:    change.NewStore(filepath.Join(worktree.Dir, r.opts.Config.Change.Dir)),
			roles:      roles,
		}
		if err := l.resolveAdapters(r.opts.Config); err != nil {
			return nil, err
		}
		if l.state.TaskText == "" {
			if laneTodo, _, err := l.loadTodo(); err == nil {
				if task, ok := locate(laneTodo, phase.Number, saved.Task); ok {
					l.cur().TaskText = change.NormalizeTaskText(task.Text)
				}
			}
		}
		if err := r.saveLane(l); err != nil {
			return nil, err
		}
		lanes = append(lanes, l)
	}
	return lanes, nil
}

// runLanes runs prepared lanes in a work queue of at most teams workers.
func (r *runner) runLanes(ctx context.Context, lanes []*lane) error {
	if len(lanes) == 0 {
		return nil
	}
	workers := min(r.teams(), len(lanes))
	var mu sync.Mutex
	next := 0
	var firstErr error
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				mu.Lock()
				if firstErr != nil || next >= len(lanes) {
					mu.Unlock()
					return
				}
				index := next
				next++
				mu.Unlock()

				err := lanes[index].runPhase(ctx)
				if err == nil {
					continue
				}
				if errors.Is(err, errLaneHalted) {
					return
				}
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
		})
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}
	if r.isHalted() {
		return fmt.Errorf("%w: %s", ErrStopped, r.run.StopReason)
	}
	return nil
}

// runPhase runs one lane's phase: its tasks, then the handoff.
func (l *lane) runPhase(ctx context.Context) error {
	saved := l.state.Phase
	for {
		if err := ctx.Err(); err != nil {
			return l.stopContext(ctx)
		}
		if l.r.isHalted() {
			l.state.Status = LaneStopped
			_ = l.save()
			return errLaneHalted
		}
		todo, _, err := l.loadTodo()
		if err != nil {
			return err
		}
		phase, ok := phaseByNumber(todo, saved)
		if !ok {
			return l.stop(fmt.Sprintf("phase %d disappeared from the lane design", saved))
		}
		for l.cur().Task <= len(phase.Tasks) && phase.Tasks[l.cur().Task-1].Done {
			l.cur().Task = l.cur().Task + 1
			l.cur().Round = 1
			l.cur().TaskText = ""
		}
		if l.cur().Task > len(phase.Tasks) {
			if err := l.endPhase(ctx, phase); err != nil {
				return err
			}
			l.state.Status = LaneDone
			return l.save()
		}
		task := phase.Tasks[l.cur().Task-1]
		if err := l.task(ctx, todo, phase, task); err != nil {
			return err
		}
		l.cur().Task = l.cur().Task + 1
		l.cur().Round = 1
		l.cur().TaskText = ""
		if err := l.save(); err != nil {
			return err
		}
	}
}

// landGroup combines a finished group into the run worktree, one lane at a
// time in design order. Each lane leaves one checkpoint for its phase. A
// conflict or a failed combined verify starts an integration round.
func (r *runner) landGroup(
	ctx context.Context,
	todo *change.Todo,
	group change.Group,
) (bool, error) {
	for r.run.Group.Landed < len(group.Phases) {
		index := r.run.Group.Landed
		phase := group.Phases[index]
		// A conflict stopped landing at this lane and its integration did not
		// finish. Resume that round before trying the merge again.
		if r.run.Group.Integrating {
			if err := r.finishConflictIntegration(ctx, todo, group, index, phase); err != nil {
				return false, err
			}
			continue
		}
		// Start every landing from the last landed tree. A crash after an
		// earlier attempt wrote a merged or conflicted tree, but before it
		// saved, then replays that landing instead of merging on top of it.
		if err := r.worktree.ResetToTree(r.landedTree()); err != nil {
			return false, fmt.Errorf("reset run worktree before landing phase %d: %w", phase.Number, err)
		}
		worktree, conflict, err := r.landLane(index, phase, todo)
		if err != nil {
			return false, err
		}
		if conflict != nil {
			if err := r.worktree.ResetToTree(conflict.Tree); err != nil {
				return false, r.stop(fmt.Sprintf(
					"write conflicted tree landing phase %d: %v", phase.Number, err,
				))
			}
			if err := r.setIntegrationProblem(IntegrationProblem{
				Conflicts: conflict.Conflicts,
			}); err != nil {
				return false, err
			}
			if err := r.finishConflictIntegration(ctx, todo, group, index, phase); err != nil {
				return false, err
			}
			continue
		}
		r.run.Group.Landed = index + 1
		if err := r.save(); err != nil {
			return false, err
		}
		// Remove the lane only after the landed checkpoint is saved. A crash
		// before this point resumes at the same lane with its worktree intact.
		if worktree != nil {
			if err := worktree.Remove(true); err != nil {
				return false, fmt.Errorf("remove landed lane: %w", err)
			}
		}
	}

	last := group.Phases[len(group.Phases)-1]
	if err := r.integrateCombinedTree(ctx, todo, group, last); err != nil {
		return false, err
	}
	if err := r.lane().materialize(); err != nil {
		return false, err
	}
	r.run.Round = 1

	next, ok := nextPhase(todo, group.Phases[len(group.Phases)-1].Number)
	if !ok {
		r.run.Group = nil
		return true, r.finish()
	}
	// The lineup in force after a group is the last lane's, the way a
	// sequential boundary keeps the previous phase's agents.
	if last, ok := FindLineup(r.run.Roster, group.Phases[len(group.Phases)-1].Number); ok {
		roles := last.Roles(r.roles.MaxRounds)
		if !roles.Equal(r.roles) {
			r.roles = roles
			r.run.Roles = &roles
			if err := r.resolveAdapters(r.opts.Config); err != nil {
				return false, err
			}
		}
	}
	// Record the new phase and clear the group in one save. A crash in this
	// window resumes at the landed group, which advances again, rather than
	// rerunning the group's ticks or losing the next phase's progress.
	r.beginPhase(next)
	r.run.Group = nil
	if err := r.save(); err != nil {
		return false, err
	}
	// Another group can follow this one. The loop starts its lineups.
	if _, ok := groupStartingAt(todo, next.Number); ok && r.teams() > 1 {
		r.progress()
		return false, nil
	}
	if err := r.selectRoles(ctx, next); err != nil {
		if ctx.Err() != nil {
			return false, r.stopContext(ctx)
		}
		return false, err
	}
	r.progress()
	return false, nil
}

// landedTree is the run worktree's tree before the next lane lands: the group
// base, or the checkpoint the last landing or conflict integration wrote.
func (r *runner) landedTree() string {
	if r.run.Group.Landed == 0 || len(r.run.Checkpoints) == 0 {
		return r.run.Group.Base
	}
	return r.run.Checkpoints[len(r.run.Checkpoints)-1].Commit
}

// landLane merges one finished lane into the run worktree. It returns the lane
// worktree so the caller can remove it after saving the checkpoint. A conflict
// returns the conflicted merge instead of changing the run worktree; the caller
// writes it and starts an integration round.
func (r *runner) landLane(
	index int,
	phase change.Phase,
	todo *change.Todo,
) (*gitx.Worktree, *gitx.MergeResult, error) {
	r.mu.Lock()
	saved := cloneLaneState(r.run.Group.Lanes[index])
	r.mu.Unlock()
	if saved.Phase != phase.Number {
		return nil, nil, r.stop(fmt.Sprintf(
			"landing order is wrong: lane %d is phase %d, group phase %d",
			index+1,
			saved.Phase,
			phase.Number,
		))
	}
	if saved.Status != LaneDone {
		return nil, nil, r.stop(fmt.Sprintf(
			"cannot land phase %d: its lane is %s",
			phase.Number,
			saved.Status,
		))
	}
	worktree, err := r.repo.EnsureWorktree(saved.Worktree, saved.Branch, r.run.Group.Base)
	if err != nil {
		return nil, nil, err
	}
	designPath := filepath.ToSlash(filepath.Join(
		r.opts.Config.Change.Dir,
		r.opts.Slug,
		change.DesignFile,
	))
	baseBody, err := r.repo.FileAt(r.run.Group.Base, designPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read group base design: %w", err)
	}
	laneChanges := change.NewStore(filepath.Join(worktree.Dir, r.opts.Config.Change.Dir))
	laneChange, err := laneChanges.Get(r.opts.Slug)
	if err != nil {
		return nil, nil, err
	}
	laneDesign, err := laneChange.LoadDesign()
	if err != nil {
		return nil, nil, err
	}
	// Ticks never conflict because the run ticks them again after the merge.
	body, reverted, err := change.RevertTicks(string(baseBody), laneDesign.Body)
	if err != nil {
		return nil, nil, r.stop(fmt.Sprintf("untick lane phase %d: %v", phase.Number, err))
	}
	if len(reverted) > 0 {
		if err := fsx.WriteFile(laneDesign.Path, []byte(body)); err != nil {
			return nil, nil, err
		}
	}

	laneTree, err := worktree.Tree()
	if err != nil {
		return nil, nil, err
	}
	oursTree, err := r.worktree.Tree()
	if err != nil {
		return nil, nil, err
	}
	merged, err := r.repo.MergeTrees(r.run.Group.Base, oursTree, laneTree)
	if err != nil {
		return nil, nil, err
	}
	if len(merged.Conflicts) > 0 {
		return worktree, &merged, nil
	}
	if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return nil, nil, err
	}
	if err := r.tickPhase(phase); err != nil {
		return nil, nil, err
	}
	message := fmt.Sprintf("Phase %d: %s", phase.Number, displayPhaseName(phase))
	if err := r.saveCheckpoint(
		fmt.Sprintf("phase-%d", phase.Number),
		message,
		phase,
		todo,
		laneTotals(saved),
	); err != nil {
		return nil, nil, err
	}
	r.run.Nits = append(r.run.Nits, saved.Nits...)
	r.report("landed phase %d (%s)", phase.Number, displayPhaseName(phase))
	return worktree, nil, nil
}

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

// tickPhase ticks every task in a landed phase in the run design.
func (r *runner) tickPhase(phase change.Phase) error {
	runDesign, _, err := r.lane().readDesign()
	if err != nil {
		return err
	}
	ticked := runDesign.Body
	for _, task := range phase.Tasks {
		var found bool
		ticked, found, err = change.SetTaskDone(ticked, phase.Number, task.Text, true)
		if err != nil {
			return err
		}
		if !found {
			return r.stop(fmt.Sprintf(
				"cannot tick phase %d task %q after landing",
				phase.Number,
				task.Text,
			))
		}
	}
	return fsx.WriteFile(runDesign.Path, []byte(ticked))
}

// saveCheckpoint snapshots the run worktree under a named checkpoint and
// appends it to the replay list.
func (r *runner) saveCheckpoint(
	name, message string,
	phase change.Phase,
	todo *change.Todo,
	totals taskUsageTotals,
) error {
	lastTask := 0
	if len(phase.Tasks) > 0 {
		lastTask = globalTask(todo, phase, len(phase.Tasks))
	}
	ref := fmt.Sprintf("refs/good-vibes/%s/%s", r.opts.Slug, name)
	snapshot, err := r.worktree.Snapshot(ref, message)
	if err != nil {
		return fmt.Errorf("checkpoint %s: %w", name, err)
	}
	r.run.Checkpoints = append(r.run.Checkpoints, Checkpoint{
		Name:            name,
		Ref:             snapshot.Ref,
		Commit:          snapshot.Commit,
		Tree:            snapshot.Tree,
		Phase:           phase.Number,
		PhaseName:       phase.Name,
		Task:            lastTask,
		Message:         message,
		DurationMS:      totals.duration.Milliseconds(),
		CostUSD:         totals.costUSD,
		HasCost:         totals.hasCost,
		InputTokens:     totals.inputTokens,
		OutputTokens:    totals.outputTokens,
		CacheReadTokens: totals.cacheReadTokens,
		At:              r.opts.Now().UTC().Format(time.RFC3339),
	})
	return nil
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

// refToken makes a group name safe for a git ref.
func refToken(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-.")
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
		l.observe(EventWorkerStarted, func(event *Event) {
			event.Agent = 0
			event.AgentRole = l.lineup().Worker
			event.State = AgentWorking
			event.Detail = fmt.Sprintf("integration round %d", round)
		})
		workerErr := l.runWorker(
			ctx,
			prompt,
			fmt.Sprintf("integration-%s-r%d.log", refToken(group.Name), round),
		)
		if workerErr != nil {
			l.clearTask()
			return taskUsageTotals{}, workerErr
		}
		l.observe(EventWorkerDone, func(event *Event) {
			event.Agent = 0
			event.AgentRole = l.lineup().Worker
			event.State = AgentPassed
		})
		if err := l.revertAgentTicks(design.Body, design.Path); err != nil {
			l.clearTask()
			return taskUsageTotals{}, err
		}
		if err := l.restoreBranch(); err != nil {
			l.clearTask()
			return taskUsageTotals{}, err
		}

		l.observe(EventVerifyStarted, nil)
		l.verifyName = fmt.Sprintf("verify-integrate-%s-r%d.log", refToken(group.Name), round)
		verification := l.runVerify(ctx, 0, reviewScopePhase)
		l.verifyName = ""
		l.lastVerify = verification
		l.observe(EventVerifyDone, func(event *Event) {
			event.Verify = l.cur().Verify
		})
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

// laneTotals sums the spend of every checkpoint a lane wrote, including the
// handoff that folds into its last checkpoint.
func laneTotals(saved LaneState) taskUsageTotals {
	var totals taskUsageTotals
	for _, checkpoint := range saved.Checkpoints {
		totals.duration += time.Duration(checkpoint.DurationMS) * time.Millisecond
		totals.costUSD += checkpoint.CostUSD
		totals.hasCost = totals.hasCost || checkpoint.HasCost
		totals.inputTokens += checkpoint.InputTokens
		totals.outputTokens += checkpoint.OutputTokens
		totals.cacheReadTokens += checkpoint.CacheReadTokens
	}
	return totals
}

// cloneLaneState copies a lane's slices and map so the saved snapshot never
// shares memory with a running lane.
func cloneLaneState(state LaneState) LaneState {
	state.Sessions = maps.Clone(state.Sessions)
	state.Checkpoints = slices.Clone(state.Checkpoints)
	state.Nits = slices.Clone(state.Nits)
	return state
}

// joinPhrases joins names with commas and a final "and".
func joinPhrases(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " and " + names[1]
	default:
		return strings.Join(names[:len(names)-1], ", ") + ", and " + names[len(names)-1]
	}
}
