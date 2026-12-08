package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gitx"
)

// errLaneHalted reports a lane that stopped because a sibling stopped the run.
// The sibling's error carries the reason the run stops with.
var errLaneHalted = errors.New("lane halted")

// teams is how many lanes a group may run at once. One means no parallelism.
func (r *runner) teams() int {
	return r.policy.Teams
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
		return false, r.runRecorder().Stop(fmt.Sprintf("parallel group %q needs at least two phases", group.Name))
	}
	if err := r.repo.CheckMergeTreeSupport(); err != nil {
		return false, r.runRecorder().Stop(err.Error())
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
			Budgets:  newBudgets(),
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
			current = planned.Roles(r.lane().maxRounds())
		}
		if r.opts.SelectRoles != nil {
			picked, err := r.opts.SelectRoles(ctx, RoleRequest{
				Change:    r.opts.Slug,
				Mode:      r.run.Profile,
				Phase:     phase.Number,
				PhaseName: phase.Name,
				MaxRounds: r.lane().maxRounds(),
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
		current.MaxRounds = r.lane().maxRounds()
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
			return nil, r.runRecorder().
				Stop(fmt.Sprintf("lane phase %d is no longer in group %q", saved.Phase, group.Name))
		}
		if saved.Status == LaneDone {
			continue
		}
		if r.opts.Plan != nil {
			// A resume gets a fresh round budget, like the sequential loop.
			saved.Round = 1
			saved.resetGateFailures()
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
		roles := r.lane().lineup()
		if planned, ok := FindLineup(r.run.Roster, phase.Number); ok {
			roles = planned.Roles(r.lane().maxRounds())
		}
		l, err := newGroupLane(r, index, &saved, worktree, roles)
		if err != nil {
			return nil, err
		}
		if err := l.ensureEnv(); err != nil {
			return nil, fmt.Errorf("prepare lane %d environment: %w", saved.Phase, err)
		}
		if l.cur().TaskText == "" {
			if laneTodo, _, err := l.loadTodo(); err == nil {
				if task, ok := locate(laneTodo, phase.Number, saved.Task); ok {
					l.cur().TaskText = change.NormalizeTaskText(task.Text)
				}
			}
		}
		if err := l.save(); err != nil {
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

				rec := lanes[index].recorder()
				r.registerLane(rec)
				err := lanes[index].runPhase(ctx)
				r.unregisterLane(rec)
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
	saved := l.cur().Phase
	for {
		if err := ctx.Err(); err != nil {
			return l.recorder().Stop(stopReason(ctx))
		}
		if l.r.isHalted() {
			l.store.setStatus(LaneStopped)
			_ = l.save()
			return errLaneHalted
		}
		todo, _, err := l.loadTodo()
		if err != nil {
			return err
		}
		phase, ok := phaseByNumber(todo, saved)
		if !ok {
			return l.recorder().Stop(fmt.Sprintf("phase %d disappeared from the lane design", saved))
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
			l.retire()
			l.store.setStatus(LaneDone)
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
		worktree, conflict, err := r.landLane(ctx, index, phase, todo)
		if err != nil {
			return false, err
		}
		if conflict != nil {
			if err := r.worktree.ResetToTree(conflict.merge.Tree); err != nil {
				return false, r.runRecorder().Stop(fmt.Sprintf(
					"write conflicted tree landing phase %d: %v", phase.Number, err,
				))
			}
			if err := r.setConflictProblem(conflict.merge.Conflicts, conflict.derived); err != nil {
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
	if err := r.materialize(); err != nil {
		return false, err
	}
	r.run.Round = 1

	next, ok := nextPhase(todo, group.Phases[len(group.Phases)-1].Number)
	if !ok {
		r.run.Group = nil
		if err := r.beginFinalGate(); err != nil {
			return false, err
		}
		return true, r.complete(ctx)
	}
	// The lineup in force after a group is the last lane's, the way a
	// sequential boundary keeps the previous phase's agents. Save it now but
	// wait to build the adapters until the phase moves below, so their names
	// and report lines carry the new phase.
	if last, ok := FindLineup(r.run.Roster, group.Phases[len(group.Phases)-1].Number); ok {
		roles := last.Roles(r.lane().maxRounds())
		r.lane().roles = roles
		r.run.Roles = &roles
	}
	// Record the new phase and clear the group in one save. A crash in this
	// window resumes at the landed group, which advances again, rather than
	// rerunning the group's ticks or losing the next phase's progress.
	r.beginPhase(next)
	r.run.Group = nil
	if err := r.save(); err != nil {
		return false, err
	}
	// Another group can follow this one. Retire any integration roles on the
	// run lane before the loop starts the next group's lineups.
	if _, ok := groupStartingAt(todo, next.Number); ok && r.teams() > 1 {
		r.lane().retire()
		r.progress()
		return false, nil
	}
	// The phase moved, so rebuild the sequential adapters to pick up the new
	// phase's agent names even when the lineup did not change.
	if err := r.lane().useRoles(r.lane().lineup()); err != nil {
		return false, err
	}
	if err := r.selectRoles(ctx, next); err != nil {
		if ctx.Err() != nil {
			return false, r.runRecorder().Stop(stopReason(ctx))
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

// laneConflict is a landing that needs a worker: the merged tree with markers,
// the paths the worker must resolve, and the derived paths the binary
// regenerates itself.
type laneConflict struct {
	merge   gitx.MergeResult
	derived []string
}

// splitConflicts separates the paths a worker must resolve from the derived
// files the binary regenerates. It keeps the input order, so the prompt lists
// conflicts the way git reported them.
func splitConflicts(cfg config.DocsConfig, paths []string) (rest, derived []string) {
	for _, path := range paths {
		if fix.IsDerived(cfg, path) {
			derived = append(derived, path)
			continue
		}
		rest = append(rest, path)
	}
	return rest, derived
}

// landLane merges one finished lane into the run worktree. It returns the lane
// worktree so the caller can remove it after saving the checkpoint. A conflict
// between hand-written files returns the conflicted merge instead of changing
// the run worktree; the caller writes it and starts an integration round. A
// conflict only in derived files writes the merged tree, regenerates them, and
// lands as usual, so it spends no round.
func (r *runner) landLane(
	ctx context.Context,
	index int,
	phase change.Phase,
	todo *change.Todo,
) (*gitx.Worktree, *laneConflict, error) {
	r.mu.Lock()
	saved := cloneLaneState(r.run.Group.Lanes[index])
	r.mu.Unlock()
	if saved.Phase != phase.Number {
		return nil, nil, r.runRecorder().Stop(fmt.Sprintf(
			"landing order is wrong: lane %d is phase %d, group phase %d",
			index+1,
			saved.Phase,
			phase.Number,
		))
	}
	if saved.Status != LaneDone {
		return nil, nil, r.runRecorder().Stop(fmt.Sprintf(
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
	laneBody := laneDesign.Body
	// Ticks never conflict because the run ticks them again after the merge.
	body, reverted, err := change.RevertTicks(string(baseBody), laneBody)
	if err != nil {
		return nil, nil, r.runRecorder().Stop(fmt.Sprintf("untick lane phase %d: %v", phase.Number, err))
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
		rest, derived := splitConflicts(r.opts.Config.Docs, merged.Conflicts)
		if len(rest) > 0 {
			merged.Conflicts = rest
			return worktree, &laneConflict{merge: merged, derived: derived}, nil
		}
		// Every conflict is a whole file the index writes, so the merged docs
		// are enough to regenerate them. This is the clean path, without a
		// worker turn.
		if err := r.worktree.ResetToTree(merged.Tree); err != nil {
			return nil, nil, err
		}
		if _, err := fix.Derived(ctx, r.worktree.Dir, r.opts.Config); err != nil {
			return nil, nil, fmt.Errorf(
				"regenerate derived docs after landing phase %d: %w",
				phase.Number,
				err,
			)
		}
		r.report("regenerated %d derived file(s) landing phase %d", len(derived), phase.Number)
	} else if err := r.worktree.ResetToTree(merged.Tree); err != nil {
		return nil, nil, err
	}
	if err := r.tickPhase(phase, laneBody); err != nil {
		return nil, nil, err
	}
	commitSubject, commitBody := laneCommitSummary(phase, saved.Checkpoints)
	if _, err := r.lane().checkpoint(checkpointWrite{
		Kind:    kindLanding,
		Phase:   phase,
		Todo:    todo,
		Subject: commitSubject,
		Body:    commitBody,
		Usage:   saved.Usage(),
	}); err != nil {
		return nil, nil, err
	}
	// The lane is part of the run now, so its deferred findings join the run's.
	// Resuming a replayed landing dedupes them.
	appendFollowUps(&r.run.FollowUps, saved.FollowUps)
	r.report("landed phase %d (%s)", phase.Number, displayPhaseName(phase))
	return worktree, nil, nil
}

// tickPhase ticks every task in a landed phase in the run design and carries
// over any phase review checkboxes from the lane design.
func (r *runner) tickPhase(phase change.Phase, laneBody string) error {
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
			return r.runRecorder().Stop(fmt.Sprintf(
				"cannot tick phase %d task %q after landing",
				phase.Number,
				task.Text,
			))
		}
	}
	ticked, err = change.CopyReviewScope(ticked, laneBody, change.PhaseReviewScope(phase.Number))
	if err != nil {
		return err
	}
	return fsx.WriteFile(runDesign.Path, []byte(ticked))
}

// laneCommitSummary builds a phase-level commit subject and bulleted why body
// from a finished parallel lane's checkpoints.
func laneCommitSummary(phase change.Phase, checkpoints []Checkpoint) (subject, body string) {
	subject = normalizeSubject(cleanPhaseName(phase.Number, displayPhaseName(phase)))
	if len(checkpoints) == 0 {
		return subject, ""
	}
	bullets := make([]string, 0, len(checkpoints))
	for _, cp := range checkpoints {
		bullets = append(bullets, taskBullet(cp))
	}
	return subject, strings.Join(bullets, "\n")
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

// cloneLaneState copies a lane's slices and map so the saved snapshot never
// shares memory with a running lane.
func cloneLaneState(state LaneState) LaneState {
	state.Sessions = maps.Clone(state.Sessions)
	state.Blocker = cloneBlocker(state.Blocker)
	state.Checkpoints = slices.Clone(state.Checkpoints)
	for i := range state.Checkpoints {
		state.Checkpoints[i].Usage.Roles = maps.Clone(state.Checkpoints[i].Usage.Roles)
	}
	if state.InFlight != nil {
		state.InFlight = cloneUsage(state.InFlight)
	}
	state.Review = state.Review.clone()
	state.FollowUps = slices.Clone(state.FollowUps)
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
