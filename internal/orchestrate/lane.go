package orchestrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docshape"
	"github.com/kalverra/good-vibes/internal/fix"
	"github.com/kalverra/good-vibes/internal/fsx"
	"github.com/kalverra/good-vibes/internal/gate"
	"github.com/kalverra/good-vibes/internal/gitx"
	"github.com/kalverra/good-vibes/internal/harness"
	"github.com/kalverra/good-vibes/internal/implement"
	"github.com/kalverra/good-vibes/internal/markdown"
	herdrrunner "github.com/kalverra/good-vibes/internal/runner"
)

// lane is one team's view of a run. A sequential run uses one lane on the run
// worktree; a parallel run gives each phase its own lane and worktree.
type lane struct {
	// r holds the state and services every lane shares: options, roles,
	// adapters, prompts, the run store, the display, and events.
	r *runner
	// rec builds this lane's events and sends its display updates.
	rec *recorder
	// store is where this lane keeps its position and checkpoints.
	store laneStore
	// scope names this lane among the others in its run.
	scope laneScope
	// worktree is the tree this lane edits and verifies.
	worktree *gitx.Worktree
	// changes reads and writes the change folder inside the lane's worktree.
	changes *change.Store
	// envProfile is the saved environment every fix and check command uses.
	// ensureEnv builds it for the lane's worktree when the run starts.
	envProfile []string
	// notesRoot overrides where note-writing turns put their files. A
	// ship-time resync on a closed run points it at the worktree's run folder,
	// because the change folder is gone and restoring it would add it back to
	// the branch.
	notesRoot string

	// roles, worker, reviewers, and turns are the lane's own lineup and
	// adapters. Every lane sets them when it is built or its lineup changes.
	roles     Roles
	worker    harness.Adapter
	reviewers []harness.Adapter
	// docs is the final gate's docs-pass adapter. It uses reviewer 1's role but
	// runs as its own agent, so switching between the two turns never restarts
	// either conversation.
	docs  harness.Adapter
	turns *herdrrunner.Runner
	// warmer starts the next fresh agent while verify and review run. It is
	// nil for a run without Herdr agents, unless a test injects a fake.
	warmer warmer
	// retiree stops dropped or finished lane roles and releases their grid slots.
	retiree     roleRetirer
	activeRoles []string
	// adapterKey names the phase or final-gate naming the current adapters were
	// built for, so a phase move rebuilds them even with the same lineup.
	adapterKey string

	lastVerify gate.Result
	// active is the round loop currently running on this lane.
	active *roundSpec
}

// newRunLane builds the run's single lane on the run worktree.
func newRunLane(r *runner, worktree *gitx.Worktree, changes *change.Store) *lane {
	l := &lane{
		r:        r,
		store:    &runProgress{r: r},
		worktree: worktree,
		changes:  changes,
		warmer:   r.opts.warmer,
	}
	l.rec = r.runRecorder()
	return l
}

// lane returns the run's single lane, which setup builds. Runner code calls it
// after setup; observers that can run on a failed start use the nil-safe
// wrappers such as maxRounds instead.
func (r *runner) lane() *lane {
	return r.seq
}

// cur is the lane's position, sessions, and checkpoints. The progress store
// reads the run record each time, so a replaced record is never stale.
func (l *lane) cur() *Cursor {
	return l.store.cursor()
}

// siblings are the phases running beside this lane in its group. Only a
// parallel lane has any: with one team, a group's phases run one after another
// and earlier phases are already in the tree.
func (l *lane) siblings(todo *change.Todo, phase change.Phase) []change.Phase {
	if !l.scope.parallel {
		return nil
	}
	return siblingPhases(todo, phase)
}

// taskBase is the commit the lane branched from.
func (l *lane) taskBase() string {
	return l.store.base()
}

// branchName is the lane's branch.
func (l *lane) branchName() string {
	return l.store.branch()
}

// runID is the run record's id, shared by every lane.
func (l *lane) runID() string {
	return l.r.run.ID
}

// runFile returns a path inside this lane's run folder in the worktree.
func (l *lane) runFile(name string) string {
	return filepath.Join(l.worktree.Dir, ".good-vibes", "runs", l.runID(), name)
}

// reviewerPromptPaths names the saved prompt for one reviewer turn, clears an
// old copy, and returns the view with PromptPath set plus the path inside the
// run worktree and its archive path in the project run folder. suffix separates
// the doc re-ask's prompt, so task and final turns pass "".
func (l *lane) reviewerPromptPaths(
	stem string,
	number int,
	suffix string,
	view diffView,
) (diffView, string, string) {
	name := fmt.Sprintf("%s-%d%s.prompt.md", stem, number, suffix)
	path := l.runFile(name)
	_ = os.Remove(path)
	view.PromptPath = path
	return view, path, filepath.Join(l.r.runs.Dir(l.runID()), name)
}

// profile names the run's saved profile, shared by every lane.
func (l *lane) profile() string {
	return l.r.run.Profile
}

// lineup is the agent lineup this lane runs.
func (l *lane) lineup() Roles {
	return l.roles
}

// maxRounds is the lane's round budget. Every lineup carries the run's budget.
func (l *lane) maxRounds() int {
	return l.roles.MaxRounds
}

// budgets are the attempt and failure counters for the loop the lane is in.
// A task or phase review uses the cursor; integration and the final gate own
// their own state.
func (l *lane) budgets() *Budgets {
	if l.active != nil && l.active.budgets != nil {
		return l.active.budgets
	}
	return &l.cur().Budgets
}

// maxVerifyFails is the gate-failure budget for the lane's current loop.
func (l *lane) maxVerifyFails() int {
	if l.active != nil && l.active.maxFails > 0 {
		return l.active.maxFails
	}
	return l.r.policy.MaxVerifyFails
}

// limits are the budgets this lane's events carry.
func (l *lane) limits() limits {
	budgets := l.budgets()
	return limits{
		MaxRounds:      l.maxRounds(),
		Attempt:        budgets.Attempt,
		VerifyFails:    budgets.VerifyFails,
		MaxVerifyFails: l.maxVerifyFails(),
	}
}

// repeatsLimit is how many identical gate failures in a row stop a loop. It is
// a constant because it catches a stuck worker, not a slow one.
const repeatsLimit = 3

// noChangeLimit is how many fix turns in a row may change nothing before the
// loop stops. It is a constant because it catches a stuck worker, not a slow
// one.
const noChangeLimit = 2

// workerAdapter is the lane's worker harness.
func (l *lane) workerAdapter() harness.Adapter {
	return l.worker
}

// reviewerAdapters are the lane's reviewer harnesses.
func (l *lane) reviewerAdapters() []harness.Adapter {
	return l.reviewers
}

// docsAdapter is the final gate's docs-pass harness, or nil when the pass is
// off.
func (l *lane) docsAdapter() harness.Adapter {
	return l.docs
}

// save persists this lane's progress through its recorder.
func (l *lane) save() error {
	return l.recorder().Save()
}

// setStep records the kind of turn in flight. Reviewer turns run in parallel on
// one lane, so the write holds the run lock that save holds while it encodes.
func (l *lane) setStep(step string) {
	l.recorder().Update(func(cur *Cursor) {
		cur.Step = step
	})
}

// saveStep records the step and saves the lane before its turn runs.
func (l *lane) saveStep(step string) error {
	l.setStep(step)
	return l.save()
}

// beginTask starts an in-flight usage window for one task.
func (l *lane) beginTask() {
	l.recorder().BeginWindow()
}

// closeWindow closes the active task window, sets its duration from the start
// time, clears InFlight, and returns the closed usage.
func (l *lane) closeWindow() Usage {
	return l.recorder().CloseWindow()
}

// spendWindow runs fn inside a usage window of its own and returns what fn
// spent, even when fn fails. A review outside any task window would otherwise
// record nowhere, because usage only lands in an open window. When a window is
// already open, fn's spend lands there and the returned usage is empty, so
// nothing counts twice.
func (l *lane) spendWindow(fn func() error) (Usage, error) {
	if l.recorder().windowOpen() {
		return Usage{}, fn()
	}
	l.beginTask()
	err := fn()
	return l.closeWindow(), err
}

// foldPhaseUsage adds review spend to the phase's last checkpoint, the same
// place a handoff's spend already lives. A phase with no checkpoint has
// nowhere to hold it.
func (l *lane) foldPhaseUsage(phase change.Phase, spent Usage) {
	checkpoints := l.cur().Checkpoints
	if len(checkpoints) == 0 {
		return
	}
	last := &checkpoints[len(checkpoints)-1]
	if last.Phase != phase.Number {
		return
	}
	last.Usage = last.Usage.Add(spent)
}

// foldFinalUsage adds the final gate's spend to the last checkpoint, which the
// summary re-snapshot keeps. The gate has no phase of its own, so the last
// checkpoint is where its spend belongs.
func (l *lane) foldFinalUsage(spent Usage) {
	checkpoints := l.cur().Checkpoints
	if len(checkpoints) == 0 {
		return
	}
	last := &checkpoints[len(checkpoints)-1]
	last.Usage = last.Usage.Add(spent)
}

// clearRoleSessions drops the conversations a changed lineup cannot reuse.
func (l *lane) clearRoleSessions() {
	for key := range l.cur().Sessions {
		if strings.HasPrefix(key, "worker") || strings.HasPrefix(key, "reviewer") {
			delete(l.cur().Sessions, key)
		}
	}
}

// clearTask clears any active in-flight window without saving it.
func (l *lane) clearTask() {
	l.recorder().ClearWindow()
}

// addRoleUsage folds one harness usage delta into the active window under a
// model bucket.
func (l *lane) addRoleUsage(role, model string, usage harness.Usage) {
	l.recorder().Record(role, model, usage)
}

// recordUsage folds one usage delta into the active window and tells the
// display. Streamed notes and a runner's returned result both go through here,
// so headless and hosted turns record usage the same way.
func (l *lane) recordUsage(role string, agent int, spec Role, usage harness.Usage) {
	l.addRoleUsage(role, l.usageModel(spec, usage), usage)
	l.observe(EventUsage, func(event *Event) {
		event.Detail = role
		event.Agent = agent
		event.AgentRole = spec
		event.Usage = usage
	})
}

// unknownModel buckets usage whose role names no model, so no token goes
// unaccounted for.
const unknownModel = "unknown"

// usageModel names the model a turn's spend belongs to. A harness that reports
// its own model wins. Otherwise the role's configured model names the bucket,
// and an unset model still gets one.
func (l *lane) usageModel(spec Role, usage harness.Usage) string {
	if usage.Model != "" {
		return usage.Model
	}
	if model := modelFor(l.r.opts.Config, spec); model != "" {
		return model
	}
	return unknownModel
}

// addRoleDuration records one turn's wall-clock time against its role.
func (l *lane) addRoleDuration(role string, duration time.Duration) {
	l.recorder().RecordTurn(role, duration)
}

// addVerifyDuration records one gate's wall-clock time in the active window.
func (l *lane) addVerifyDuration(duration time.Duration) {
	l.recorder().RecordVerify(duration)
}

// addCommands folds one turn's shell commands into the run's command list and,
// for a worker turn, saves the slow configured-check commands it ran by hand so
// the next worker prompt can name them.
func (l *lane) addCommands(role string, commands []harness.CommandRun) {
	l.recorder().RecordCommands(commands)
	if role != "worker" || len(commands) == 0 {
		return
	}
	handRuns := handRunsForTurn(commands, l.r.opts.Config)
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		cur.HandRuns = handRuns
	}); err != nil {
		l.r.report("warning: save hand runs: %v", err)
	}
}

// addCheckTally folds one gate's per-check results into the run's gate tally.
func (l *lane) addCheckTally(checks []gate.CheckResult) {
	l.recorder().RecordCheckTally(checks)
}

// takeHandRuns returns the last worker turn's hand runs for the next prompt and
// clears them in memory. The next step save persists the clear, so a prompt
// that never runs leaves the saved nudge in place.
func (l *lane) takeHandRuns() []HandRun {
	var runs []HandRun
	l.recorder().Update(func(cur *Cursor) {
		if len(cur.HandRuns) == 0 {
			return
		}
		runs = slices.Clone(cur.HandRuns)
		cur.HandRuns = nil
	})
	return runs
}

// agentRole names a role's Herdr agent. Every lane adds its phase so a new
// phase gets its own agents.
func (l *lane) agentRole(role string) string {
	return fmt.Sprintf("%s-p%d", role, l.cur().Phase)
}

// recorder returns this lane's event recorder, building it when a test or a
// hand-built lane did not.
func (l *lane) recorder() *recorder {
	if l.rec == nil {
		l.rec = newRecorder(l.r, l.store, l.scope.number, l.limits)
	}
	return l.rec
}

// observe sends one event with this lane's position filled in.
func (l *lane) observe(kind EventKind, mutate func(*Event)) {
	l.recorder().Emit(kind, mutate)
}

// observePhase sends an event that names a phase.
func (l *lane) observePhase(kind EventKind, phase change.Phase) {
	l.observe(kind, func(event *Event) {
		event.Phase = phase.Number
		event.PhaseName = phase.Name
		event.Roles = l.lineup()
	})
}

// observeTask sends an event that names the task about to run.
func (l *lane) observeTask(kind EventKind, phase change.Phase, task change.Task) {
	l.observe(kind, func(event *Event) {
		event.Phase = phase.Number
		event.PhaseName = phase.Name
		event.TaskText = change.NormalizeTaskText(task.Text)
		event.Roles = l.lineup()
	})
}

// progress sends this lane's position to the display.
func (l *lane) progress() {
	l.recorder().Progress()
}

// lastCheckpointBase is the commit a task review diff starts from, or the run
// base before the first checkpoint.
func (l *lane) lastCheckpointBase() string {
	base := l.taskBase()
	if len(l.cur().Checkpoints) > 0 {
		base = l.cur().Checkpoints[len(l.cur().Checkpoints)-1].Commit
	}
	return base
}

// phaseStartBase is the commit a phase review diff starts from: the last
// checkpoint before the phase, or the run base for the first phase.
func (l *lane) phaseStartBase(phase int) string {
	base := l.taskBase()
	for _, checkpoint := range l.cur().Checkpoints {
		if checkpoint.Phase >= phase {
			break
		}
		base = checkpoint.Commit
	}
	return base
}

// workingSet lists the files changed through the last checkpoint, marking the
// ones this phase changed. It returns "" before the first checkpoint or when a
// git read fails; a failed read reports a warning and never stops the turn.
func (l *lane) workingSet(phase int) string {
	checkpoints := l.cur().Checkpoints
	if len(checkpoints) == 0 {
		return ""
	}
	last := checkpoints[len(checkpoints)-1].Commit
	stats, err := l.worktree.DiffStatBetweenTrees(l.taskBase(), last)
	if err != nil {
		l.r.report("warning: working set: %v", err)
		return ""
	}
	phasePaths, err := l.worktree.ChangedBetweenTrees(l.phaseStartBase(phase), last)
	if err != nil {
		l.r.report("warning: working set: %v", err)
		return ""
	}
	changeDir := filepath.Join(l.r.opts.Config.Change.Dir, l.r.opts.Slug)
	return workingSetSection(stats, phasePaths, changeDir)
}

// cadence is the current phase's review cadence. A lineup saved before
// per-phase cadence has none and uses the run setting.
func (l *lane) cadence() string {
	if c := l.lineup().Cadence; c != "" {
		return c
	}
	return l.r.policy.Cadence
}

// reviewsPerTask reports whether every task gets its own reviewer turn.
func (l *lane) reviewsPerTask() bool {
	return l.cadence() == config.CadenceTask
}

// reviewsPhase reports whether reviewers check the whole phase once.
func (l *lane) reviewsPhase() bool {
	return l.cadence() == config.CadencePhase
}

// task runs one task through worker, verify, review, and approval.
func (l *lane) task(
	ctx context.Context,
	todo *change.Todo,
	phase change.Phase,
	task change.Task,
) error {
	if l.cur().TaskText == "" {
		l.cur().TaskText = change.NormalizeTaskText(task.Text)
		l.cur().NoteAsked = false
	}
	if change.NormalizeTaskText(task.Text) != l.cur().TaskText {
		return l.recorder().Stop(fmt.Sprintf(
			"task text changed: started with %q, design now says %q",
			l.cur().TaskText,
			change.NormalizeTaskText(task.Text),
		))
	}
	global := globalTask(todo, phase, l.cur().Task)
	l.beginTask()
	l.observeTask(EventTaskStarted, phase, task)

	// A "Docs: none (...)" task asks for no edits, so approve it without a
	// worker, verify, or review turn. The approval still ticks the box and
	// writes the checkpoint.
	if task.IsDocsNone() {
		l.r.report("task %d: %s (skipped: no docs needed)", global, task.Text)
		if err := l.approve(task, phase, global); err != nil {
			return err
		}
		return nil
	}

	cur := l.cur()
	var reviewFn func(ctx context.Context, v gate.Result) (reviewOutcome, error)
	if l.reviewsPerTask() {
		reviewFn = func(ctx context.Context, v gate.Result) (reviewOutcome, error) {
			verdicts, err := l.review(ctx, task, global, v, l.lastCheckpointBase(), reviewScopeTask, reviewHistoryOn)
			if err != nil {
				return reviewOutcome{}, err
			}
			return l.splitReviewOutcome(verdicts), nil
		}
	}

	return runRounds(ctx, l, roundSpec{
		label:     fmt.Sprintf("task %d", global),
		roundsMsg: fmt.Sprintf("for task %d: %s", global, task.Text),
		round:     &cur.Round,
		maxRounds: l.lineup().MaxRounds,
		budgets:   &cur.Budgets,
		maxFails:  l.r.policy.MaxVerifyFails,
		stage:     &localStage{stage: stageWork},
		feedback:  &fileFeedback{l: l},
		save:      l.save,
		msgs: roundMessages{
			verifyFailed: "verify failed",
			issues:       "%d issue(s); sending the task back",
		},
		work: func(ctx context.Context) error {
			l.r.report("task %d, round %d: %s", global, cur.Round, task.Text)
			l.progress()
			current, _, err := l.readDesign()
			if err != nil {
				return err
			}
			if err := l.workerTurn(
				ctx,
				current.Body,
				phase,
				task,
				global,
				l.siblings(todo, phase),
			); err != nil {
				return err
			}
			// The turn settled, so the next fresh worker can start while verify,
			// review, and the checkpoint run.
			l.warmAhead(ctx, todo, phase)
			_, afterTurn, err := l.readDesign()
			if err != nil {
				return err
			}
			if err := l.checkTaskText(afterTurn, phase); err != nil {
				return err
			}
			return l.ensureTaskNote(ctx, phase, task, global)
		},
		verify: func(ctx context.Context) gate.Result {
			return l.verifyAttempt(
				ctx,
				verifyLogName(cur.Phase, global, cur.Attempt, reviewScopeTask),
				l.changedSince(l.lastCheckpointBase()),
			)
		},
		review: reviewFn,
		approve: func(_ context.Context, _ gate.Result) error {
			return l.approve(task, phase, global)
		},
		nextRound: cur.nextReviewRound,
	})
}

// ensureTaskNote checks the task's note after a worker turn. A missing or
// incomplete note gets one short fix turn in the live session, outside the
// round and gate budgets. A note still missing after that gets a placeholder
// and a warning, so a forgotten note never stops the run.
func (l *lane) ensureTaskNote(ctx context.Context, phase change.Phase, task change.Task, global int) error {
	path := l.taskNotePath(global)
	if l.taskNoteOK(path) {
		return nil
	}
	if !l.cur().NoteAsked {
		l.cur().NoteAsked = true
		if err := l.save(); err != nil {
			return err
		}
		l.r.report("task %d wrote no notes; asking once", global)
		prompt := renderNoteFix(noteFixPrompt{Global: global, Task: task, NotePath: path})
		if err := l.workerAttempt(
			ctx,
			prompt,
			fmt.Sprintf("worker-note-p%d-t%d.log", phase.Number, global),
			fmt.Sprintf("task %d note", global),
			harness.Step{Kind: StepTask, Phase: phase.Number, Task: global},
		); err != nil {
			return err
		}
		_, todo, err := l.readDesign()
		if err != nil {
			return err
		}
		if err := l.checkTaskText(todo, phase); err != nil {
			return err
		}
		if l.taskNoteOK(path) {
			return nil
		}
	}
	l.r.report("warning: task %d wrote no notes after one ask; writing a placeholder", global)
	if err := fsx.WriteFile(path, []byte(renderPlaceholderNote(global, task))); err != nil {
		l.r.report("warning: write task note: %v", err)
	}
	return nil
}

// ensurePhaseFixNote checks the note a phase fix turn owes. A fix round gets no
// second ask, so a missing note becomes a placeholder and a warning instead of
// an empty Phase review fix entry in the handoff.
func (l *lane) ensurePhaseFixNote(phase change.Phase) {
	path := l.phaseFixNotePath(phase.Number)
	if l.taskNoteOK(path) {
		return
	}
	l.r.report("warning: phase %d review fix wrote no notes; writing a placeholder", phase.Number)
	if err := fsx.WriteFile(path, []byte(renderPhaseFixPlaceholder(phase.Number))); err != nil {
		l.r.report("warning: write phase %d review fix note: %v", phase.Number, err)
	}
}

// taskNoteOK reports whether the task note at path passes CheckTaskNote.
func (l *lane) taskNoteOK(path string) bool {
	body, err := os.ReadFile(path) //nolint:gosec // run folder path
	return err == nil && change.CheckTaskNote(string(body)) == nil
}

// checkTaskText stops when the worker reworded the current task.
func (l *lane) checkTaskText(todo *change.Todo, phase change.Phase) error {
	current, ok := locate(todo, phase.Number, l.cur().Task)
	if !ok {
		return l.recorder().Stop(fmt.Sprintf("task %d disappeared from the design", l.cur().Task))
	}
	if change.NormalizeTaskText(current.Text) != l.cur().TaskText {
		return l.recorder().Stop(fmt.Sprintf(
			"task text changed during the round: expected %q, design now says %q",
			l.cur().TaskText,
			change.NormalizeTaskText(current.Text),
		))
	}
	return nil
}

// gateBudgetStop stops the lane when gate failures exhaust a budget. label
// names the task, phase, group, or gate in the stop text.
func (l *lane) gateBudgetStop(label string) error {
	budgets := l.budgets()
	failed := l.failedChecks()
	if budgets.NoChange >= noChangeLimit {
		return l.recorder().Stop(fmt.Sprintf(
			"worker made no changes in %d turns in a row for %s; still failing: %s. "+
				"The worker may be blocked by a host permission or gate. "+
				"Check its transcript, fix the cause, then resume.",
			noChangeLimit,
			label,
			failed,
		))
	}
	if budgets.VerifyFails > l.maxVerifyFails() {
		return l.recorder().Stop(fmt.Sprintf(
			"verify failed %d times in a row for %s: %s",
			budgets.VerifyFails,
			label,
			failed,
		))
	}
	if budgets.Repeats >= repeatsLimit {
		return l.recorder().Stop(fmt.Sprintf(
			"the same verify failure came back %d times for %s: %s",
			repeatsLimit,
			label,
			failed,
		))
	}
	return nil
}

// failedChecks names the checks the last gate run failed.
func (l *lane) failedChecks() string {
	names := l.lastVerify.FailedNames()
	if len(names) == 0 {
		return "the gate failed"
	}
	return strings.Join(names, ", ")
}

// progressSnapshot records the worktree around a fix turn. A lane without a
// worktree reports an error, which the caller counts as a change so the guard
// never stops a run on uncertainty.
func (l *lane) progressSnapshot(ctx context.Context) (map[string]string, error) {
	if l.worktree == nil {
		return nil, errors.New("lane has no worktree")
	}
	return gate.Snapshot(ctx, l.worktree.Dir)
}

// progressChanged reports whether a fix turn changed the worktree. Routine
// writes under the notes folder do not count as progress unless the failing
// gate output actually referenced that path, so a worker fixing a linter error
// on a note still re-runs the gate while an unrelated note-only turn stays a
// no-op. Edits to assembled phase handoffs (handoffs/phase-*.md) always count.
func (l *lane) progressChanged(before, after map[string]string, lastVerify gate.Result) bool {
	ignored := l.progressIgnorePrefixes()
	for _, path := range gate.ChangedPaths(before, after) {
		if !hasAnyPrefix(path, ignored) || verifyMentionsPath(lastVerify, path) {
			return true
		}
	}
	return false
}

// verifyMentionsPath reports whether any failing check in res named path in its
// output. Normalizing backslashes keeps matching consistent across platforms.
func verifyMentionsPath(res gate.Result, path string) bool {
	if path == "" {
		return false
	}
	for _, check := range res.Checks {
		if check.Status != gate.Failed {
			continue
		}
		if strings.Contains(strings.ReplaceAll(check.Output, "\\", "/"), path) {
			return true
		}
	}
	return false
}

// progressIgnorePrefixes are the repo-relative note folders whose writes are
// bookkeeping rather than progress.
func (l *lane) progressIgnorePrefixes() []string {
	if l.worktree == nil {
		return nil
	}
	var dirs []string
	if l.changes != nil {
		dirs = append(dirs, filepath.Join(l.changes.Dir(l.r.opts.Slug), change.HandoffsDir, change.NotesDir))
	}
	if l.notesRoot != "" {
		dirs = append(dirs, l.notesRoot)
	}
	prefixes := make([]string, 0, len(dirs))
	for _, dir := range dirs {
		rel, err := filepath.Rel(l.worktree.Dir, dir)
		if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		prefixes = append(prefixes, filepath.ToSlash(rel)+"/")
	}
	return prefixes
}

// hasAnyPrefix reports whether path sits under one of prefixes.
func hasAnyPrefix(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// notesDir is the worktree's task and phase-fix note folder.
func (l *lane) notesDir() string {
	if l.notesRoot != "" {
		return l.notesRoot
	}
	return filepath.Join(l.changes.Dir(l.r.opts.Slug), change.HandoffsDir, change.NotesDir)
}

// taskNotePath is where a task worker writes its note.
func (l *lane) taskNotePath(global int) string {
	return filepath.Join(l.notesDir(), change.TaskNoteName(global))
}

// phaseFixNotePath is where a phase review fix turn writes its note.
func (l *lane) phaseFixNotePath(phase int) string {
	return filepath.Join(l.notesDir(), change.PhaseFixNoteName(phase))
}

// finalFixNotePath is where a final gate fix turn writes its note.
func (l *lane) finalFixNotePath() string {
	return filepath.Join(l.notesDir(), change.FinalFixNoteName())
}

// integrateNotePath is where a parallel group integration turn writes its note.
func (l *lane) integrateNotePath(group string) string {
	return filepath.Join(l.notesDir(), change.IntegrateNoteName(group))
}

// feedbackName is the feedback file for this lane. A group lane adds its phase
// tag so two teams never write the same file.
func (l *lane) feedbackName() string {
	if l.scope.tag == "" {
		return "feedback.md"
	}
	return fmt.Sprintf("feedback-%s.md", l.scope.tag)
}

// failAttempt writes the feedback the next worker turn reads. label names the
// task, phase, or integration in the header. note words a failure that repeats
// or followed a turn that changed nothing.
func (l *lane) failAttempt(label string, verification gate.Result, verdicts []Verdict, note failureNote) {
	feedback := mergeFeedback(label, verification, verdicts, note)
	path := filepath.Join(l.r.runs.Dir(l.runID()), l.feedbackName())
	if err := fsx.WriteFile(path, []byte(feedback)); err != nil {
		l.r.report("warning: write feedback: %v", err)
	}
	l.observe(EventFeedback, func(event *Event) {
		event.Detail = label
		event.Verify = l.cur().Verify
		event.Issues = len(issues(verdicts))
	})
}

// approve ticks the task, saves a checkpoint, and records the review.
func (l *lane) approve(
	task change.Task,
	phase change.Phase,
	global int,
) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	body, found, err := change.SetTaskDone(design.Body, phase.Number, task.Text, true)
	if err != nil {
		return err
	}
	if !found {
		return l.recorder().Stop(fmt.Sprintf("approved task %d is no longer in the design", global))
	}
	if err := fsx.WriteFile(design.Path, []byte(body)); err != nil {
		return err
	}

	checkpoint, err := l.checkpoint(checkpointWrite{
		Kind:  kindTask,
		Phase: phase,
		Task:  global,
		Text:  task.Text,
	})
	if err != nil {
		return err
	}
	l.clearTaskReviewerSessions()
	// Worker sessions are task-scoped: fix rounds share one, and the next task
	// starts fresh so earlier tool output does not pile up in its context.
	delete(l.cur().Sessions, "worker")
	l.cur().NoteAsked = false
	l.cur().Review = nil

	if err := l.save(); err != nil {
		return err
	}
	l.r.report("approved task %d: %s (%s)", global, task.Text, checkpoint.Ref)
	l.observe(EventApproved, func(event *Event) {
		event.Detail = checkpoint.Ref
		event.Issues = 0
	})
	return nil
}

// reviewPhase reviews the whole phase under phase cadence and runs fix rounds
// until reviewers approve or the round limit stops the run.
func (l *lane) reviewPhase(ctx context.Context, phase change.Phase) error {
	if !l.reviewsPhase() || len(l.reviewerAdapters()) == 0 {
		return nil
	}
	defer l.clearTask()

	cur := l.cur()
	scope := change.PhaseReviewScope(phase.Number)
	entry := stageReview
	if cur.PhaseReview {
		entry = stageWork
	}

	return runRounds(ctx, l, roundSpec{
		label:     fmt.Sprintf("phase %d", phase.Number),
		roundsMsg: fmt.Sprintf("for phase %d: %s", phase.Number, phase.Name),
		round:     &cur.Round,
		maxRounds: l.lineup().MaxRounds,
		budgets:   &cur.Budgets,
		maxFails:  l.r.policy.MaxVerifyFails,
		stage: &localStage{
			stage: entry,
			onSet: func(s roundStage) bool {
				next := s == stageWork || s == stageVerify
				changed := cur.PhaseReview != next
				cur.PhaseReview = next
				return changed
			},
		},
		feedback: &fileFeedback{l: l, label: phaseReviewLabel(phase)},
		save:     l.save,
		msgs: roundMessages{
			verifyFailed: "verify failed",
			issues:       "%d phase issue(s); starting a fix round",
		},
		work: func(ctx context.Context) error {
			if err := l.resetReviewScope(scope); err != nil {
				return err
			}
			l.r.report("phase %d fix, round %d: %s", phase.Number, cur.Round, phase.Name)
			l.progress()
			return l.phaseFixTurn(ctx, phase)
		},
		verify: func(ctx context.Context) gate.Result {
			return l.verifyAttempt(
				ctx,
				verifyLogName(cur.Phase, 0, cur.Attempt, reviewScopePhase),
				l.changedSince(l.phaseStartBase(phase.Number)),
			)
		},
		passed: func(_ gate.Result) error {
			l.ensurePhaseFixNote(phase)
			return l.checkpointPhaseFix(phase)
		},
		review: func(ctx context.Context, _ gate.Result) (reviewOutcome, error) {
			if err := l.syncReviewScope(scope, l.lineup().Reviewers); err != nil {
				return reviewOutcome{}, err
			}
			if err := l.resetReviewScope(scope); err != nil {
				return reviewOutcome{}, err
			}
			l.r.report("phase %d review, round %d: %s", phase.Number, cur.Round, phase.Name)
			l.progress()
			var verdicts []Verdict
			spent, err := l.spendWindow(func() error {
				var reviewErr error
				verdicts, reviewErr = l.review(
					ctx,
					phaseReviewTask(phase),
					0,
					l.lastVerify,
					l.phaseStartBase(phase.Number),
					reviewScopePhase,
					reviewHistoryOn,
				)
				return reviewErr
			})
			l.foldPhaseUsage(phase, spent)
			if err != nil {
				return reviewOutcome{}, err
			}
			outcome := l.splitReviewOutcome(verdicts)
			if err := l.tickApprovedReviews(scope, l.lineup().Reviewers, outcome.verdicts); err != nil {
				return reviewOutcome{}, err
			}
			return outcome, nil
		},
		approve: func(_ context.Context, _ gate.Result) error {
			l.r.report("phase %d review approved", phase.Number)
			cur.Review = nil
			return nil
		},
		nextRound: cur.nextReviewRound,
	})
}

// phaseFixTurn runs one phase review fix worker turn.
func (l *lane) phaseFixTurn(ctx context.Context, phase change.Phase) error {
	design, todo, err := l.readDesign()
	if err != nil {
		return err
	}
	docs := l.promptDocs(l.workerAdapter(), "worker", design.Body, l.latestHandoff)
	verify := l.r.opts.Config.Implement.Verify
	prompt := renderPhaseFix(phaseFixPrompt{
		Slug:       l.r.opts.Slug,
		Phase:      phase,
		Proposal:   docs.Proposal,
		Design:     docs.Design,
		Handoff:    docs.Handoff,
		Feedback:   l.feedback(),
		Checks:     checksSection(verify.Checks),
		HandRuns:   l.takeHandRuns(),
		DesignPath: filepath.Join(l.changes.Dir(l.r.opts.Slug), change.DesignFile),
		NotePath:   l.phaseFixNotePath(phase.Number),
		GateFailed: l.lastGateFailed(),
		Siblings:   l.siblings(todo, phase),
	})

	l.beginTask()
	return l.workerAttempt(
		ctx,
		prompt,
		fmt.Sprintf("worker-p%d-review-a%d.log", phase.Number, l.cur().Attempt),
		fmt.Sprintf("phase %d review fix, attempt %d", phase.Number, l.cur().Attempt),
		harness.Step{Kind: StepPhaseFix, Phase: phase.Number},
	)
}

// checkpointPhaseFix records a phase review fix as its own checkpoint on top of
// the phase's last task.
func (l *lane) checkpointPhaseFix(phase change.Phase) error {
	_, err := l.checkpoint(checkpointWrite{Kind: kindPhaseFix, Phase: phase})
	return err
}

// shouldReviewHandoff reports whether a phase boundary spends reviewer turns.
// Task-scoped reviewers already checked every task, so a handoff review there
// mostly rubber-stamps the worker's notes.
func (l *lane) shouldReviewHandoff() bool {
	if len(l.reviewerAdapters()) == 0 {
		return false
	}
	// Under change cadence no reviewer saw the phase, so there is nothing for
	// a reviewer session to carry into the handoff.
	if l.cadence() == config.CadenceChange {
		return false
	}
	return l.r.policy.ReviewerSession != "task"
}

// endPhase assembles the phase handoff from the phase's notes and has
// reviewers check it. No worker turn runs at the phase end.
func (l *lane) endPhase(ctx context.Context, phase change.Phase) error {
	l.r.report("phase %d done: %s", phase.Number, phase.Name)
	if err := l.reviewPhase(ctx, phase); err != nil {
		return err
	}
	l.observePhase(EventHandoffStart, phase)
	// A run saved by an older binary may have stopped during its handoff worker
	// turn. That turn no longer exists, so drop the marker and its open window.
	// A close-out turn the run stopped on still exists, so its pending marker
	// stays and the resume settles that turn instead of sending the prompt
	// again.
	if err := l.abandonTurn("worker"); err != nil {
		return err
	}
	if err := l.saveStep(StepHandoff); err != nil {
		return err
	}

	handoffPath := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.HandoffsDir,
		fmt.Sprintf("phase-%d.md", phase.Number))
	files, err := l.phaseFiles(phase)
	if err != nil {
		return err
	}
	notes := l.phaseNotes(phase)
	handoff := change.AssembleHandoff(phase, notes, files, l.runLog(phase))
	// An old run may have paid a worker for a handoff before notes existed. Keep
	// that file and add only the sections the binary now owns. The binary's own
	// assembled file is always rebuilt, so a resume never stacks a second run
	// log or reviewer check on it.
	if old := readHandoffFile(handoffPath); old != "" && shouldKeepHandoff(old, notes) {
		handoff = keepExistingHandoff(old, files, l.runLog(phase))
	}
	if err := fsx.WriteFile(handoffPath, []byte(handoff)); err != nil {
		return err
	}

	if l.shouldReviewHandoff() {
		var verdicts []Verdict
		spent, err := l.spendWindow(func() error {
			var reviewErr error
			verdicts, reviewErr = l.reviewHandoff(ctx, phase, handoff)
			return reviewErr
		})
		l.foldPhaseUsage(phase, spent)
		if err != nil {
			return err
		}
		if len(verdicts) > 0 {
			handoff += renderReviewerCheck(verdicts)
			if err := fsx.WriteFile(handoffPath, []byte(handoff)); err != nil {
				return err
			}
		}
	}
	if _, err := l.checkpoint(checkpointWrite{Kind: kindHandoff, Phase: phase}); err != nil {
		return err
	}
	if err := l.save(); err != nil {
		return err
	}
	l.observePhase(EventHandoffDone, phase)
	return nil
}

// earlierTaskNotes returns the notes of tasks approved before the current one
// in the same phase, in checkpoint order. A Docs: none task stays in the list
// with an empty note, and EarlierTasksBrief leaves it out.
func (l *lane) earlierTaskNotes(phase change.Phase, global int) []change.TaskNote {
	var notes []change.TaskNote
	for _, checkpoint := range l.cur().Checkpoints {
		if checkpoint.Phase != phase.Number || checkpoint.Task <= 0 || checkpoint.Task >= global {
			continue
		}
		notes = append(notes, change.TaskNote{
			Global: checkpoint.Task,
			Text:   checkpoint.Message,
			Note:   l.readNote(l.taskNotePath(checkpoint.Task)),
		})
	}
	return notes
}

// phaseNotes returns the phase's task notes in checkpoint order, with the
// phase review fix note once. A missing note body stays empty.
func (l *lane) phaseNotes(phase change.Phase) []change.TaskNote {
	var notes []change.TaskNote
	fixAdded := false
	for _, checkpoint := range l.cur().Checkpoints {
		if checkpoint.Phase != phase.Number {
			continue
		}
		if checkpoint.Task > 0 {
			notes = append(notes, change.TaskNote{
				Global: checkpoint.Task,
				Text:   checkpoint.Message,
				Note:   l.readNote(l.taskNotePath(checkpoint.Task)),
			})
			continue
		}
		if fixAdded || !strings.HasPrefix(checkpoint.Name, fmt.Sprintf("phase-%d-review-", phase.Number)) {
			continue
		}
		notes = append(notes, change.TaskNote{
			Text: "Phase review fix",
			Note: l.readNote(l.phaseFixNotePath(phase.Number)),
			Fix:  true,
		})
		fixAdded = true
	}
	return notes
}

// readNote reads a note file, or "" when it is missing.
func (l *lane) readNote(path string) string {
	body, err := os.ReadFile(path) //nolint:gosec // run folder path
	if err != nil {
		return ""
	}
	return string(body)
}

// shouldKeepHandoff reports whether an existing phase-<n>.md is an old
// worker-written handoff rather than the binary's assembled one. A worker's
// handoff is prose under Done; assembly gives every task its own ### Task
// heading. A phase whose notes are missing on an old run keeps the worker's
// file, while an all-Docs: none phase has no worker file to keep.
func shouldKeepHandoff(body string, notes []change.TaskNote) bool {
	for _, note := range notes {
		if strings.TrimSpace(note.Note) != "" {
			return false
		}
	}
	done, ok := markdown.SectionBody(body, docshape.HandoffDone)
	if !ok {
		return false
	}
	return !hasTaskHeading(done)
}

// hasTaskHeading reports whether a section body has a level-three Task
// heading, which only the assembled handoff writes under Done.
func hasTaskHeading(body string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		level, text, ok := markdown.ParseHeading(line)
		if ok && level == 3 && strings.HasPrefix(text, "Task ") {
			return true
		}
	}
	return false
}

// keepExistingHandoff keeps an old worker-written handoff and adds the sections
// the binary owns when they are missing.
func keepExistingHandoff(body string, files []string, runLog string) string {
	body = strings.TrimRight(body, "\n") + "\n"
	if !markdown.HasSection(body, "Files touched") {
		body += "\n" + change.HandoffFilesSection(files)
	}
	if !markdown.HasSection(body, "Run log") {
		if log := strings.TrimSpace(runLog); log != "" {
			body += "\n" + log + "\n"
		}
	}
	return body
}

// phaseFiles returns the paths changed since the phase began, leaving out the
// change folder, which holds the binary's own bookkeeping.
func (l *lane) phaseFiles(phase change.Phase) ([]string, error) {
	changed, err := l.worktree.ChangedSince(l.phaseStartBase(phase.Number))
	if err != nil {
		return nil, fmt.Errorf("list phase %d files: %w", phase.Number, err)
	}
	root, err := filepath.Rel(l.worktree.Dir, l.changes.Dir(l.r.opts.Slug))
	if err != nil {
		return nil, fmt.Errorf("locate the change folder: %w", err)
	}
	prefix := filepath.ToSlash(root) + "/"
	files := changed[:0]
	for _, file := range changed {
		if !strings.HasPrefix(file, prefix) {
			files = append(files, file)
		}
	}
	return files, nil
}

// runLog is the binary's record appended to every phase handoff.
func (l *lane) runLog(phase change.Phase) string {
	var checkpoints []string
	for _, checkpoint := range l.cur().Checkpoints {
		if checkpoint.Phase == phase.Number {
			checkpoints = append(checkpoints, checkpoint.Name)
		}
	}
	verifyLine := l.lastVerify.Summary()
	var b strings.Builder
	b.WriteString("\n## Run log\n\n")
	fmt.Fprintf(&b, "- Mode: %s\n", l.profile())
	fmt.Fprintf(&b, "- Checkpoints: %s\n", strings.Join(checkpoints, ", "))
	fmt.Fprintf(&b, "- Verify: %s\n", verifyLine)
	fmt.Fprintf(&b, "- Rounds used: %d of %d; verify failures: %d\n",
		l.cur().Round, l.lineup().MaxRounds, l.cur().VerifyTotal)
	return b.String()
}

// promptDocs are the static documents the first turn of a session carries.
type promptDocs struct {
	// Fresh is true when the turn starts a session. A continuing session
	// already holds these documents, so every field is empty.
	Fresh    bool
	Proposal string
	Design   string
	Handoff  string
}

// promptDocs returns the static documents for a turn in the role's session.
// The design is the technical contract, so the proposal is sent only when
// there is no design. The design's TODO is cut, since the prompt carries the
// current task. handoff loads the inlined handoffs, already cut to their
// forward-looking sections; nil sends none. When adapter reports that the saved
// session will not resume, the stale token is cleared so this turn sends the
// full prompt and starts a new conversation.
func (l *lane) promptDocs(
	adapter harness.Adapter,
	sessionKey, design string,
	handoff func() string,
) promptDocs {
	if session := l.cur().Sessions[sessionKey]; session != "" {
		if probe, ok := adapter.(harness.SessionProbe); ok && !probe.Resumes(session) {
			l.cur().Sessions[sessionKey] = ""
		}
	}
	if l.cur().Sessions[sessionKey] != "" {
		return promptDocs{}
	}
	docs := promptDocs{Fresh: true, Design: change.TrimDesign(design)}
	if strings.TrimSpace(design) == "" {
		docs.Proposal = l.readProposal()
	}
	if handoff != nil {
		docs.Handoff = handoff()
	}
	return docs
}

// readProposal loads the worktree proposal body, or "".
func (l *lane) readProposal() string {
	ch, err := l.changes.Get(l.r.opts.Slug)
	if err != nil {
		return ""
	}
	prop, err := ch.LoadProposal()
	if err != nil || prop == nil {
		return ""
	}
	return prop.Body
}

// readDesign loads the worktree design and its TODO.
func (l *lane) readDesign() (*change.Design, *change.Todo, error) {
	ch, err := l.changes.Get(l.r.opts.Slug)
	if err != nil {
		return nil, nil, err
	}
	design, err := ch.LoadDesign()
	if err != nil {
		return nil, nil, err
	}
	todo, err := design.Todo()
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", design.Path, err)
	}
	return design, todo, nil
}

// loadTodo loads the design and TODO.
func (l *lane) loadTodo() (*change.Todo, *change.Design, error) {
	design, todo, err := l.readDesign()
	return todo, design, err
}

// latestHandoff returns the forward-looking sections of the newest handoff,
// or "".
func (l *lane) latestHandoff() string {
	ch, err := l.changes.Get(l.r.opts.Slug)
	if err != nil {
		return ""
	}
	handoff, err := ch.LatestHandoff()
	if err != nil || handoff == nil {
		return ""
	}
	return change.ForwardHandoff(handoff.Body)
}

// workerTurn runs one worker attempt for a task and undoes forbidden edits.
func (l *lane) workerTurn(
	ctx context.Context,
	designBody string,
	phase change.Phase,
	task change.Task,
	global int,
	siblings []change.Phase,
) error {
	designPath := filepath.Join(l.changes.Dir(l.r.opts.Slug), change.DesignFile)
	notePath := l.taskNotePath(global)
	verify := l.r.opts.Config.Implement.Verify
	checks := checksSection(verify.Checks)
	handRuns := l.takeHandRuns()
	prompt := ""
	if l.gateFixEligible() {
		// The live session already holds the task and its documents, so the
		// short gate-fix prompt is enough.
		prompt = renderGateFix(gateFixPrompt{
			Global:     global,
			Task:       task,
			Feedback:   l.feedback(),
			Checks:     checks,
			HandRuns:   handRuns,
			DesignPath: designPath,
			NotePath:   notePath,
			Siblings:   siblings,
		})
	} else {
		docs := l.promptDocs(l.workerAdapter(), "worker", designBody, l.latestHandoff)
		var todo []change.Phase
		earlier := ""
		workingSet := ""
		if docs.Fresh {
			// Re-read the design so the TODO's ticks are current, and give the
			// whole plan to the fresh session only; a fix round already holds it.
			loaded, _, err := l.loadTodo()
			if err != nil {
				return err
			}
			todo = loaded.Phases
			earlier = change.EarlierTasksBrief(l.earlierTaskNotes(phase, global))
			workingSet = l.workingSet(phase.Number)
		}
		prompt = renderWorker(workerPrompt{
			Slug:       l.r.opts.Slug,
			Todo:       todo,
			Task:       task,
			Global:     global,
			Proposal:   docs.Proposal,
			Design:     docs.Design,
			Handoff:    docs.Handoff,
			Feedback:   l.feedback(),
			Checks:     checks,
			HandRuns:   handRuns,
			DesignPath: designPath,
			NotePath:   notePath,
			Earlier:    earlier,
			WorkingSet: workingSet,
			GateFailed: l.lastGateFailed(),
			Siblings:   siblings,
		})
	}
	return l.workerAttempt(
		ctx,
		prompt,
		fmt.Sprintf("worker-p%d-t%d-a%d.log", phase.Number, global, l.cur().Attempt),
		fmt.Sprintf("attempt %d", l.cur().Attempt),
		harness.Step{Kind: StepTask, Phase: phase.Number, Task: global},
	)
}

// checkEnvironment runs the opted-in each_turn readiness checks before a
// worker turn. A failing check stops the run, or holds the worker turn in place
// and re-runs the checks every implement.wait.poll until they pass. The worker
// turn has not started, so a pre-check hold sets no pending marker and nothing
// can double send.
//
// The checks run from the lane's worktree, because that is the tree the worker
// writes.
func (l *lane) checkEnvironment(ctx context.Context) error {
	checks := l.r.opts.Config.Implement.PreChecks
	if !hasEachTurnPreCheck(checks) {
		return nil
	}
	dir := l.r.opts.ProjectDir
	if l.worktree != nil {
		dir = l.worktree.Dir
	}
	run := func(runCtx context.Context) error {
		return implement.RunPreChecks(runCtx, implement.PreCheckOptions{
			Dir:      dir,
			Checks:   checks,
			Exec:     l.r.opts.PreCheckExec,
			EachTurn: true,
			Warn:     func(line string) { l.r.report("%s", line) },
			Now:      l.r.opts.Now,
		})
	}
	err := run(ctx)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return l.recorder().Stop(stopReason(ctx))
	}
	if l.r.waitTimeout <= 0 {
		return l.recorder().Stop(err.Error())
	}
	// A failed pre-check before a worker turn holds like any other blocker. The
	// worker has not started, so only the blocker and hold are saved.
	blocker, hold := l.newPreCheckHold(err)
	if saveErr := l.savePreCheckHold(blocker, hold); saveErr != nil {
		return saveErr
	}
	for {
		if !l.waitPreCheck(ctx, hold.Until) {
			return l.stopPreCheck(ctx, hold, err)
		}
		err = run(ctx)
		if err == nil {
			return l.clearBlocker("worker")
		}
		if ctx.Err() != nil {
			return l.stopPreCheck(ctx, hold, err)
		}
		// The check failed again. Keep the first deadline and refresh the
		// message in case a different check now fails.
		blocker, check := preCheckBlocker(err)
		hold.Check = check
		if saveErr := l.savePreCheckHold(blocker, hold); saveErr != nil {
			return saveErr
		}
	}
}

// newPreCheckHold builds the blocker and hold a failed per-turn check saves.
// The first failing check's name rides on the hold, so a view words the
// heading without parsing the readiness report.
func (l *lane) newPreCheckHold(err error) (*Blocker, *Hold) {
	blocker, check := preCheckBlocker(err)
	hold := l.newHold(HoldPreCheck)
	hold.Check = check
	return blocker, hold
}

// savePreCheckHold saves a failed per-turn check as a worker blocker and a
// pre-check hold without touching pending, because the worker turn never
// started. A hold can last minutes, so the save sends its own state event.
func (l *lane) savePreCheckHold(blocker *Blocker, hold *Hold) error {
	savedBlocker := *blocker
	savedHold := *hold
	if err := l.recorder().SaveWith(func(cur *Cursor) {
		cur.Blocker = &savedBlocker
		cur.Hold = &savedHold
	}); err != nil {
		return err
	}
	l.observe(EventState, nil)
	return nil
}

// preCheckBlocker words a failed per-turn check for a person and names the
// first failing check. The question is the readiness report, so it carries the
// failing checks and their output; the remedy is every configured next action
// that clears them. A view words its heading from the name instead of parsing
// the report.
func preCheckBlocker(err error) (*Blocker, string) {
	blocker := &Blocker{Role: "worker", Question: err.Error()}
	var checkErr *implement.PreCheckError
	if !errors.As(err, &checkErr) {
		return blocker, ""
	}
	check := ""
	if len(checkErr.Failures) > 0 {
		check = checkErr.Failures[0].Name
	}
	remedies := make([]string, 0, len(checkErr.Failures))
	for _, failure := range checkErr.Failures {
		if remedy := strings.TrimSpace(failure.Remedy); remedy != "" {
			remedies = append(remedies, remedy)
		}
	}
	blocker.Remedy = strings.Join(remedies, " ")
	return blocker, check
}

// waitPreCheck waits one poll interval, or reports false when the hold's
// deadline, the run deadline, or a halt ends the wait.
func (l *lane) waitPreCheck(ctx context.Context, until time.Time) bool {
	waitCtx, done := l.holdContext(ctx, until)
	defer done()
	timer := time.NewTimer(l.r.waitPoll)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-waitCtx.Done():
		return false
	}
}

// stopPreCheck ends a pre-check hold as a stop that keeps the saved blocker.
// A deadline uses the readiness report as the reason, as today's stop does. It
// leaves pending alone: a worker prompt that was already in flight still
// settles on resume instead of being sent again.
func (l *lane) stopPreCheck(ctx context.Context, hold *Hold, err error) error {
	reason := ""
	switch {
	case ctx.Err() != nil:
		reason = stopReason(ctx)
	case l.r.isHalted():
	case !l.r.opts.Now().Before(hold.Until):
		reason = err.Error()
	}
	var saved *Blocker
	if saveErr := l.recorder().SaveWith(func(cur *Cursor) {
		saved = nextBlocker(cur.Blocker, "worker", "", nil)
		cur.Blocker = saved
		cur.Hold = nil
	}); saveErr != nil {
		return saveErr
	}
	if reason == "" {
		reason = blockedReason(saved)
	}
	return l.recorder().Stop(reason)
}

// hasEachTurnPreCheck reports whether any enabled check opts into a per-turn
// run.
func hasEachTurnPreCheck(checks map[string]config.PreCheckConfig) bool {
	for _, check := range checks {
		if check.EachTurn && !check.Disabled {
			return true
		}
	}
	return false
}

// workerAttempt runs one worker turn with its events, then resets anything the
// worker did that only the binary may do. Tasks, phase review fixes, and
// integration rounds all start an attempt this way. It checks the environment
// first, so a lapsed host gate stops the run before the worker spends a turn.
func (l *lane) workerAttempt(
	ctx context.Context,
	prompt, logName, detail string,
	step harness.Step,
) error {
	if err := l.checkEnvironment(ctx); err != nil {
		return err
	}
	worker := l.lineup().Worker
	_, err := l.takeTurn(ctx, turnSpec{
		role:       "worker",
		spec:       worker,
		agent:      0,
		adapter:    l.workerAdapter(),
		prompt:     prompt,
		step:       step,
		sessionKey: "worker",
		logName:    logName,
		detail:     detail,
		stream:     true,
		touch:      mayTouchWork(),
	})
	if err == nil {
		return nil
	}
	if failure, ok := errors.AsType[*turnFailure](err); ok {
		return l.recorder().Stop(failure.Error())
	}
	return err
}

// verifyAttempt runs verify with its events and keeps the result for the
// reviewers and the handoff.
func (l *lane) verifyAttempt(
	ctx context.Context,
	logName string,
	changed []string,
) gate.Result {
	l.observe(EventVerifyStarted, nil)
	started := l.r.opts.Now()
	verification := l.runVerify(ctx, logName, changed)
	l.addVerifyDuration(l.r.opts.Now().Sub(started))
	l.lastVerify = verification
	l.observe(EventVerifyDone, func(event *Event) {
		event.Verify = l.cur().Verify
	})
	return verification
}

// useRoles sets the lane's lineup, starts its Herdr runner when the run uses
// panes, and rebuilds the worker and reviewer adapters under the lane's phase
// names. Repeating the same lineup in the same phase keeps the working
// adapters, which keeps their panes and the conversations that go with them.
func (l *lane) useRoles(roles Roles) error {
	return l.resolveRoles(
		roles,
		l.agentRole,
		fmt.Sprintf("phase-%d", l.cur().Phase),
		l.reportLabel,
		false,
	)
}

// useFinalRoles is useRoles with the final gate's names, which carry no phase
// suffix so the gate keeps its own agents. The docs pass gets its own adapter
// when the gate's policy turns it on.
func (l *lane) useFinalRoles(roles Roles) error {
	label := func(role string) string { return "final " + role }
	return l.resolveRoles(roles, finalAgentRole, "final", label, l.r.policy.DocsPass)
}

// resolveRoles builds the lane's adapters under the names the namer returns.
func (l *lane) resolveRoles(
	roles Roles,
	namer func(string) string,
	key string,
	label func(string) string,
	withDocs bool,
) error {
	docsReady := !withDocs || l.docs != nil
	if l.adapterKey == key && sameAgents(roles, l.roles) && docsReady {
		l.roles.MaxRounds = roles.MaxRounds
		l.roles.Cadence = roles.Cadence
		return nil
	}
	if !sameAgents(roles, l.roles) {
		// Sessions belong to the agents that made them.
		l.clearRoleSessions()
	}
	cfg := l.r.opts.Config
	if cfg.Implement.Runner == config.RunnerHerdr {
		if l.turns == nil {
			var warnFn func(string)
			if l.r.opts.Observer != nil {
				warnFn = func(msg string) {
					l.r.reportWarning("%s", msg)
				}
			}
			turns, err := herdrrunner.New(herdrrunner.Options{
				Worktree:  l.worktree.Dir,
				RunID:     l.runID(),
				Change:    l.r.opts.Slug,
				Grid:      l.r.grid(),
				Reviewers: len(roles.Reviewers),
				Split:     cfg.Implement.HerdrSplit,
				Environ:   l.r.opts.Environ,
				Stderr:    l.r.opts.Stderr,
				Warn:      warnFn,
				Prices:    l.r.opts.Prices,
			})
			if err != nil {
				return err
			}
			l.turns = turns
			// Warm-ahead runs through the same hosted runner. A test may have
			// injected a fake, which owns the calls then.
			if l.warmer == nil {
				l.warmer = turns
				l.r.registerWarmer(turns)
			}
			if l.retiree == nil {
				l.retiree = turns
			}
			l.r.report("%s", l.reportLabel(runnerReport(l.r.opts.Environ, cfg.Implement.HerdrSplit)))
		}
		l.turns.SetReviewers(len(roles.Reviewers))
	}
	l.roles = roles

	workerRole := namer("worker")
	worker, err := l.r.opts.Harness(roles.Worker.Harness, harnessOptions(cfg, roles.Worker.Harness))
	if err != nil {
		return err
	}
	worker, err = l.wrapAdapter(worker, workerRole, roleSignature(cfg, roles.Worker))
	if err != nil {
		return err
	}
	l.worker = worker
	l.r.reportRole(label("worker"), roles.Worker)
	newRoles := make([]string, 0, 2+len(roles.Reviewers))
	if l.retiree != nil {
		newRoles = append(newRoles, workerRole)
	}
	reviewers := make([]harness.Adapter, 0, len(roles.Reviewers))
	for i, role := range roles.Reviewers {
		revRole := namer(fmt.Sprintf("reviewer-%d", i+1))
		adapter, err := l.r.opts.Harness(role.Harness, harnessOptions(cfg, role.Harness))
		if err != nil {
			return err
		}
		adapter, err = l.wrapAdapter(
			adapter,
			revRole,
			roleSignature(cfg, role),
		)
		if err != nil {
			return err
		}
		if l.retiree != nil {
			newRoles = append(newRoles, revRole)
		}
		l.r.reportRole(label("reviewer"), role)
		reviewers = append(reviewers, adapter)
	}
	var docsAdapter harness.Adapter
	if withDocs && len(roles.Reviewers) > 0 {
		docsRole := namer("docs")
		adapter, err := l.r.opts.Harness(
			roles.Reviewers[0].Harness,
			harnessOptions(cfg, roles.Reviewers[0].Harness),
		)
		if err != nil {
			return err
		}
		adapter, err = l.wrapAdapter(adapter, docsRole, roleSignature(cfg, roles.Reviewers[0]))
		if err != nil {
			return err
		}
		if l.retiree != nil {
			newRoles = append(newRoles, docsRole)
		}
		l.r.reportRole(label("docs"), roles.Reviewers[0])
		docsAdapter = adapter
	}
	l.reviewers = reviewers
	l.docs = docsAdapter
	l.adapterKey = key
	if l.retiree != nil {
		l.retireDroppedRoles(newRoles)
		l.activeRoles = newRoles
	}
	if cfg.Implement.Permissions == "yolo" {
		l.r.report("warning: permissions = yolo; the worker and reviewers skip harness permission checks")
	}
	return nil
}

type roleRetirer interface {
	Retire(ctx context.Context, role string) error
}

// retireDroppedRoles stops any previously resolved role not in keep and frees
// its grid slot.
func (l *lane) retireDroppedRoles(keep []string) {
	if l.retiree == nil || len(l.activeRoles) == 0 {
		return
	}
	var dropped []string
	for _, role := range l.activeRoles {
		if !slices.Contains(keep, role) {
			dropped = append(dropped, role)
		}
	}
	if len(dropped) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), warmCloseTimeout)
	defer cancel()
	for _, role := range dropped {
		if err := l.retiree.Retire(ctx, role); err != nil {
			l.r.report("warning: retire role %s: %v", role, err)
		}
	}
}

// retire stops every role this lane resolved and releases their grid slots.
// Called when a lane finishes, never on a stop path.
func (l *lane) retire() {
	if len(l.activeRoles) == 0 {
		return
	}
	l.retireDroppedRoles(nil)
	l.activeRoles = nil
}

// reportLabel prefixes a report name with the lane's phase. A group lane adds
// its phase so two teams' reports stay apart; the run lane leaves it plain.
func (l *lane) reportLabel(name string) string {
	if l.scope.tag == "" {
		return name
	}
	return fmt.Sprintf("phase %s %s", strings.TrimPrefix(l.scope.tag, "p"), name)
}

// wrapAdapter sends a lane's turns to its own Herdr pane.
func (l *lane) wrapAdapter(adapter harness.Adapter, role, signature string) (harness.Adapter, error) {
	if l.turns == nil {
		return adapter, nil
	}
	return l.turns.WrapWith(adapter, role, signature)
}

// workerPermissions is Edit unless the project opted into yolo.
func (l *lane) workerPermissions() harness.Permissions {
	if l.r.opts.Config.Implement.Permissions == "yolo" {
		return harness.Yolo
	}
	return harness.Edit
}

// syncReviewScope updates `## Reviews` for scope to match roles, preserving
// existing `[x]` marks for unchanged reviewers.
func (l *lane) syncReviewScope(scope string, roles []Role) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	names := make([]string, len(roles))
	for i, role := range roles {
		names[i] = role.String()
	}
	updated, err := change.SyncReviews(design.Body, scope, names)
	if err != nil {
		return err
	}
	if updated == design.Body {
		return nil
	}
	return fsx.WriteFile(design.Path, []byte(updated))
}

// resetReviewScope resets every checkbox in scope back to `[ ]`.
func (l *lane) resetReviewScope(scope string) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	updated, err := change.ResetReviews(design.Body, scope)
	if err != nil {
		return err
	}
	if updated == design.Body {
		return nil
	}
	return fsx.WriteFile(design.Path, []byte(updated))
}

// tickApprovedReviews updates each reviewer's checkbox in scope to match its
// verdict (`[x]` when approved, `[ ]` when changes were requested).
func (l *lane) tickApprovedReviews(scope string, roles []Role, verdicts []Verdict) error {
	design, _, err := l.readDesign()
	if err != nil {
		return err
	}
	body := design.Body
	for i, verdict := range verdicts {
		reviewer := verdict.Reviewer
		if i < len(roles) {
			reviewer = roles[i].String()
		}
		updated, found, err := change.SetReviewerDone(body, scope, reviewer, verdict.Approved)
		if err != nil {
			return err
		}
		if found {
			body = updated
		}
	}
	if body == design.Body {
		return nil
	}
	return fsx.WriteFile(design.Path, []byte(body))
}

// feedback reads the current feedback file, if any.
func (l *lane) feedback() string {
	content, err := os.ReadFile(filepath.Join(l.r.runs.Dir(l.runID()), l.feedbackName()))
	if err != nil {
		return ""
	}
	return string(content)
}

// changedSince returns the paths changed since a review base. A failure passes
// nil, which runs every check instead of hiding one.
func (l *lane) changedSince(base string) []string {
	changed, err := l.worktree.ChangedSince(base)
	if err != nil {
		l.r.report("warning: list changed files for verify: %v", err)
		return nil
	}
	return changed
}

// lastGateFailed reports whether the last recorded gate run failed. A review
// issue leaves the cursor as "passed", so only gate failures add the re-run
// rule.
func (l *lane) lastGateFailed() bool {
	return strings.HasPrefix(l.cur().Verify, "failed")
}

// gateFixEligible reports whether the next task turn can use the short gate-fix
// prompt: the worker session is live and the last attempt failed only the gate.
func (l *lane) gateFixEligible() bool {
	return l.cur().Sessions["worker"] != "" && l.lastGateFailed()
}

// runVerify runs the project's gate in the worktree and writes its log to
// logName.
func (l *lane) runVerify(
	ctx context.Context,
	logName string,
	changed []string,
) gate.Result {
	return l.verifyCommands(
		ctx,
		l.r.withFix(l.r.opts.Config.Implement.Verify, false),
		logName,
		changed,
		&l.cur().Checks,
		nil,
		l.checkStore(),
		nil,
	)
}

// withFix prepends the built-in fixing check to a gate. auto_fix is a live
// setting rather than a saved one, so implement.verify.auto_fix is the master
// switch and the final gate also reads its own key.
func (r *runner) withFix(cfg config.VerifyConfig, final bool) config.VerifyConfig {
	cfg.AutoFix = r.opts.Config.Implement.Verify.AutoFix
	if final {
		cfg.AutoFix = cfg.AutoFix && r.opts.Config.Implement.Final.Verify.AutoFix
	}
	change := filepath.ToSlash(filepath.Join(r.opts.Config.Change.Dir, r.opts.Slug))
	return fix.WithFix(cfg, r.opts.Config.Docs, change, final)
}

// checkStore is where this run keeps reusable check passes.
func (l *lane) checkStore() gate.Store {
	return gate.NewFileStore(l.r.runs.ChecksDir(l.runID()))
}

// verifyCommands runs one gate in the worktree, keeps the result for reviewers,
// and writes its log. The final gate passes its own gate config and, when a
// check opts into the fresh-once rule, an in-process store and fresh-run set.
// The rows named by into show each check's progress while the gate runs; nil
// skips the rows. pins are extra variables for this gate, applied after the
// lane's saved profile.
func (l *lane) verifyCommands(
	ctx context.Context,
	cfg config.VerifyConfig,
	logName string,
	changed []string,
	into *[]CheckState,
	pins map[string]string,
	store gate.Store,
	freshRun map[string]bool,
) gate.Result {
	if err := l.saveStep(StepVerify); err != nil {
		l.r.report("warning: save verify step: %v", err)
	}
	if err := l.ensureEnv(); err != nil {
		l.r.report("warning: prepare verify environment: %v", err)
	}
	l.seedChecks(cfg, logName, into)
	verification := gate.Run(ctx, gate.Options{
		Dir:      l.worktree.Dir,
		Config:   cfg,
		Changed:  changed,
		Progress: l.checkProgress(into, logName),
		Env:      CommandEnv(l.envProfile, pins),
		KeyEnv:   KeyEnv(l.envProfile, pins),
		Store:    store,
		FreshRun: freshRun,
	})
	l.settleChecks(into)
	l.addCheckTally(verification.Checks)
	if verification.Passed() {
		l.cur().Verify = "passed"
	} else {
		l.cur().Verify = "failed: " + strings.Join(verification.FailedNames(), ", ")
	}
	if len(verification.Moved) > 0 {
		l.r.report(
			"warning: verify checks changed files (set fix = true for a check that may write): %s",
			strings.Join(verification.Moved, ", "),
		)
	}
	if err := fsx.WriteFile(
		filepath.Join(l.r.runs.Dir(l.runID()), logName),
		[]byte(verification.Log()),
	); err != nil {
		l.r.report("warning: write verify log: %v", err)
	}
	l.lastVerify = verification
	return verification
}

// checkTailLines is how many lines of a failed check a row keeps.
const checkTailLines = 20

// seedChecks writes one queued row per configured check before the gate runs,
// so a reader sees every check the verify will run.
func (l *lane) seedChecks(cfg config.VerifyConfig, logName string, into *[]CheckState) {
	if into == nil {
		return
	}
	rows := make([]CheckState, len(cfg.Checks))
	for i, check := range cfg.Checks {
		rows[i] = CheckState{Name: check.Name, State: CheckQueued, Log: logName}
	}
	_ = l.updateChecks(into, func([]CheckState) []CheckState { return rows })
}

// checkProgress reports each gate check into this lane's rows. The gate may
// call it from several goroutines at once, so the row update and the save share
// the run lock.
func (l *lane) checkProgress(into *[]CheckState, logName string) func(int, gate.CheckResult) {
	if into == nil {
		return nil
	}
	return func(index int, check gate.CheckResult) {
		now := l.r.opts.Now()
		_ = l.updateChecks(into, func(rows []CheckState) []CheckState {
			if index < 0 || index >= len(rows) {
				return rows
			}
			row := &rows[index]
			row.Name = check.Name
			row.State = string(check.Status)
			row.Log = logName
			row.DurationMS = check.Duration.Milliseconds()
			row.Reused = check.Reused != nil
			row.ReusedFrom = ""
			if check.Reused != nil {
				row.ReusedFrom = check.Reused.Source
			}
			switch check.Status {
			case gate.Running:
				row.StartedAt = now.UTC().Format(time.RFC3339)
				row.DurationMS = 0
				row.Tail = ""
			case gate.Failed:
				row.Tail = checkTail(check.Output, checkTailLines)
			}
			return rows
		})
	}
}

// settleChecks sends one last EventCheck with the rows the gate settled on.
// Parallel checks report progress from their own goroutines, so a view can
// receive an older copy after a newer one; this event, sent after the gate has
// joined every check and before EventVerifyDone, leaves every view on the full
// result.
func (l *lane) settleChecks(into *[]CheckState) {
	if into == nil {
		return
	}
	var rows []CheckState
	l.recorder().Update(func(*Cursor) {
		rows = append([]CheckState(nil), (*into)...)
	})
	l.observe(EventCheck, func(event *Event) {
		event.Checks = rows
	})
}

// updateChecks applies mutate to this lane's check rows and saves the record.
// The recorder holds the run lock across the write, the lane copy, and the
// encode, so parallel checks and parallel lanes cannot lose a row update.
func (l *lane) updateChecks(
	into *[]CheckState,
	mutate func([]CheckState) []CheckState,
) error {
	var rows []CheckState
	err := l.recorder().SaveWith(func(*Cursor) {
		*into = mutate(*into)
		rows = append([]CheckState(nil), (*into)...)
	})
	if err != nil {
		l.r.report("warning: save verify checks: %v", err)
		return err
	}
	l.observe(EventCheck, func(event *Event) {
		event.Checks = rows
	})
	return nil
}

// checkTail keeps the last lines of a failed check's output.
func checkTail(output string, maxLines int) string {
	trimmed := strings.TrimRight(output, "\n")
	if strings.TrimSpace(trimmed) == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if maxLines > 0 && len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return strings.Join(lines, "\n")
}

// reviewFollowUpContext builds the follow-up context from the tree the last
// review judged. Round 1 has no saved tree, so it gets the zero value.
func (l *lane) reviewFollowUpContext(state *ReviewState, stem string) (reviewFollowUp, error) {
	round := 1
	if state != nil {
		round = state.Rounds + 1
	}
	followUp := reviewFollowUp{Active: state != nil && state.Reviewed != "", Round: round, Prior: round - 1}
	if !followUp.Active {
		return followUp, nil
	}
	followUp.Findings = state.Findings
	followUp.Verdicts = slices.Clone(state.Verdicts)
	fixDiff, err := l.worktree.DiffSince(state.Reviewed)
	if err != nil {
		return reviewFollowUp{}, err
	}
	fixPacket, fixLayout, err := l.writeDiffPacket(fixDiff, stem+"-fix")
	if err != nil {
		return reviewFollowUp{}, err
	}
	followUp.FixDiff = diffViewFor(fixPacket, fixLayout)
	return followUp, nil
}

// recordReview records one task or phase review round's history so a later
// round or a fresh session can follow up on it. Rounds counts every review the
// scope has spent, including rounds before a resume, while Cursor.Round resets.
// The caller's round loop saves after it decides, so a rejection and an approval
// each persist this state once.
func (l *lane) recordReview(verdicts []Verdict) error {
	tree, err := l.worktree.Tree()
	if err != nil {
		return err
	}
	state := l.cur().Review
	if state == nil {
		state = &ReviewState{}
	}
	state.Rounds++
	state.Reviewed = tree
	state.Findings = gateFindings(verdicts, nil)
	state.Verdicts = verdictPaths(verdicts)
	l.cur().Review = state
	return nil
}

// splitReviewOutcome applies the late-round rule to one task or phase review
// round. It keeps the blocking findings in the saved review, appends the
// deferred ones to the lane's follow-ups, and returns only the blocking issues
// so feedback.md sends the worker after what still blocks. The cumulative
// round survives a resume, so a late deferral does not restart at round one.
func (l *lane) splitReviewOutcome(verdicts []Verdict) reviewOutcome {
	cur := l.cur()
	if cur.Review == nil || len(verdicts) == 0 {
		return reviewOutcome{verdicts: verdicts, issues: issues(verdicts)}
	}
	kept, deferred := l.r.policy.splitReviewVerdicts(verdicts, cur.Review.Rounds)
	cur.Review.Findings = gateFindings(kept, nil)
	appendFollowUps(&cur.FollowUps, deferred)
	return reviewOutcome{verdicts: kept, issues: issues(kept)}
}

// verdictPaths lists the verdict files a review round wrote, for the next
// round's prompt.
func verdictPaths(verdicts []Verdict) []string {
	paths := make([]string, 0, len(verdicts))
	for _, verdict := range verdicts {
		if verdict.Path != "" {
			paths = append(paths, verdict.Path)
		}
	}
	return paths
}

// reviewHistory says whether a review scope keeps follow-up history across
// rounds. Task and phase reviews do. Integration reviews reuse the task prompt
// but sit outside that lifecycle, so every integration round starts fresh and
// leaves Cursor.Review alone for the next task or phase.
type reviewHistory bool

const (
	reviewHistoryOff reviewHistory = false
	reviewHistoryOn  reviewHistory = true
)

// review runs every reviewer against the diff since base and returns their
// verdicts. The scope is the prompt kind, "task" or "phase".
func (l *lane) review(
	ctx context.Context,
	task change.Task,
	global int,
	verification gate.Result,
	base string,
	scope string,
	history reviewHistory,
) ([]Verdict, error) {
	diff, err := l.worktree.DiffSince(base)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(diff) == "" {
		l.r.report("no changes since the last checkpoint; skipping reviewers")
		return nil, nil
	}
	if verification.Passed() && l.r.shouldSkipReview(diff) {
		l.r.report("review skipped: tests and docs only")
		l.observe(EventReviewSkipped, func(event *Event) {
			event.Detail = "tests and docs only"
		})
		return nil, nil
	}
	stem := fmt.Sprintf("review-t%d-a%d", global, l.cur().Attempt)
	logStem := fmt.Sprintf("review-p%d-t%d-a%d", l.cur().Phase, global, l.cur().Attempt)
	kind := StepTaskReview
	if scope == reviewScopePhase {
		stem = fmt.Sprintf("review-p%d-a%d", l.cur().Phase, l.cur().Attempt)
		logStem = stem
		kind = StepPhaseReview
	}
	packet, layout, err := l.writeDiffPacket(diff, stem)
	if err != nil {
		return nil, err
	}
	view := diffViewFor(packet, layout)
	var prior *ReviewState
	if history == reviewHistoryOn {
		prior = l.cur().Review
	}
	followUp, err := l.reviewFollowUpContext(prior, stem)
	if err != nil {
		return nil, err
	}
	rules, err := l.reviewRules(packet.Paths(), layout.Dir)
	if err != nil {
		return nil, err
	}
	context, err := l.reviewContext()
	if err != nil {
		return nil, err
	}

	design, _, err := l.readDesign()
	if err != nil {
		return nil, err
	}
	turns := make([]reviewerTurn, 0, len(l.reviewerAdapters()))
	step := harness.Step{Kind: kind, Phase: l.cur().Phase, Task: global}
	for i, adapter := range l.reviewerAdapters() {
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("%s-%d.md", stem, i+1)
		path := l.runFile(name)
		_ = os.Remove(path)
		reviewerView, promptPath, promptArchivePath := l.reviewerPromptPaths(stem, i+1, "", view)
		sessionKey := l.reviewerSessionKey(i)
		docs := l.promptDocs(adapter, sessionKey, design.Body, nil)
		reviewContext := ""
		if docs.Fresh {
			reviewContext = context
		}
		prompt, err := renderPrompt(l.r.prompts.reviewer, reviewerPrompt{
			Slug:        l.r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			Task:        task.Text,
			Diff:        reviewerView,
			Verify:      verification.Summary(),
			Scope:       scope,
			Proposal:    docs.Proposal,
			Design:      docs.Design,
			DesignPath:  design.Path,
			VerdictPath: path,
			Context:     reviewContext,
			Rules:       rules,
			FollowUp:    followUp,
		})
		if err != nil {
			return nil, l.recorder().Stop(err.Error())
		}
		if err := fsx.WriteFile(promptPath, []byte(prompt)); err != nil {
			return nil, fmt.Errorf("write task reviewer prompt: %w", err)
		}
		turnStep := step
		turnStep.Output = path
		turns = append(turns, reviewerTurn{
			role:              fmt.Sprintf("reviewer-%d", i+1),
			spec:              role,
			adapter:           adapter,
			prompt:            prompt,
			step:              turnStep,
			sessionKey:        sessionKey,
			logName:           fmt.Sprintf("%s-%d.log", logStem, i+1),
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
		return nil, l.recorder().Stop(err.Error())
	}
	if history == reviewHistoryOn {
		if err := l.recordReview(verdicts); err != nil {
			return nil, err
		}
	}
	return verdicts, nil
}

// reviewHandoff asks reviewers to check the phase handoff.
func (l *lane) reviewHandoff(
	ctx context.Context,
	phase change.Phase,
	handoff string,
) ([]Verdict, error) {
	if len(l.reviewerAdapters()) == 0 {
		return nil, nil
	}
	design, _, err := l.readDesign()
	if err != nil {
		return nil, err
	}
	context, err := l.reviewContext()
	if err != nil {
		return nil, err
	}
	rules, err := l.reviewRules(
		l.changedSince(l.phaseStartBase(phase.Number)),
		l.runFile(fmt.Sprintf("handoff-p%d", phase.Number)),
	)
	if err != nil {
		return nil, err
	}
	turns := make([]reviewerTurn, 0, len(l.reviewerAdapters()))
	for i, adapter := range l.reviewerAdapters() {
		role := l.lineup().Reviewers[i]
		name := fmt.Sprintf("handoff-p%d-%d.md", phase.Number, i+1)
		path := l.runFile(name)
		_ = os.Remove(path)
		sessionKey := l.reviewerSessionKey(i)
		docs := l.promptDocs(adapter, sessionKey, design.Body, nil)
		reviewContext := ""
		if docs.Fresh {
			reviewContext = context
		}
		prompt, err := renderPrompt(l.r.prompts.handoff, handoffReviewPrompt{
			Slug:        l.r.opts.Slug,
			Reviewer:    role.String(),
			Number:      i + 1,
			Phase:       phase,
			Proposal:    docs.Proposal,
			Design:      docs.Design,
			DesignPath:  design.Path,
			Handoff:     handoff,
			VerdictPath: path,
			Context:     reviewContext,
			Rules:       rules,
		})
		if err != nil {
			return nil, l.recorder().Stop(err.Error())
		}
		turns = append(turns, reviewerTurn{
			role:    fmt.Sprintf("reviewer-%d", i+1),
			spec:    role,
			adapter: adapter,
			prompt:  prompt,
			step: harness.Step{
				Kind:   StepHandoffReview,
				Phase:  phase.Number,
				Output: path,
			},
			sessionKey:  sessionKey,
			logName:     fmt.Sprintf("handoff-review-p%d-%d.log", phase.Number, i+1),
			touch:       mayTouchNothing(),
			reviewer:    role.String(),
			path:        path,
			archivePath: filepath.Join(l.r.runs.Dir(l.runID()), name),
		})
	}
	verdicts, err := l.runReviewers(ctx, turns)
	if err != nil {
		return nil, l.recorder().Stop(err.Error())
	}
	return verdicts, nil
}

// runReviewers runs reviewers in parallel and collects their verdicts. Their
// streams go to transcripts only, so a shared terminal writer is not raced.
// takeTurns owns the requests, the shared step save, the markers, and the
// worktree guard; this function only archives what the reviewers wrote, parses
// their verdicts, and sends the done events.
func (l *lane) runReviewers(ctx context.Context, turns []reviewerTurn) ([]Verdict, error) {
	specs := make([]turnSpec, len(turns))
	for i, turn := range turns {
		spec := turn.turnSpec
		spec.agent = turn.agentNumber(i)
		spec.detail = turn.reviewer
		spec.batch = true
		specs[i] = spec
	}
	results, batchErr := l.takeTurns(ctx, specs)
	if len(results) != len(turns) {
		return nil, batchErr
	}

	verdicts := make([]Verdict, 0, len(turns))
	var firstFailure error
	for i, turn := range turns {
		agent := turn.agentNumber(i)
		result := results[i]
		switch {
		case result.err != nil:
			l.observe(EventReviewDone, func(event *Event) {
				event.Agent = agent
				event.AgentRole = turn.spec
				event.State = AgentFailed
				event.Detail = result.err.Error()
			})
			if firstFailure == nil {
				firstFailure = fmt.Errorf("reviewer %d: %w", agent, result.err)
			}
		case result.Blocked:
			l.observe(EventReviewDone, func(event *Event) {
				event.Agent = agent
				event.AgentRole = turn.spec
				event.State = AgentBlocked
			})
			if result.Session != "" {
				l.observeSession(agent, turn.spec, result.Session)
			}
		default:
			archiveFile(turn.path, turn.archivePath)
			if turn.promptPath != "" {
				archiveFile(turn.promptPath, turn.promptArchivePath)
			}
			var verdict Verdict
			if turn.docsOnly {
				verdict = parseDocVerdictFile(turn.path, turn.reviewer)
			} else {
				verdict = requireVerdict(turn.path, turn.reviewer)
			}
			state := AgentPassed
			if !turn.docsOnly && !verdict.Approved {
				state = AgentFailed
			}
			l.observe(EventReviewDone, func(event *Event) {
				event.Agent = agent
				event.AgentRole = turn.spec
				event.State = state
				event.Issues = len(verdict.Issues)
				event.Intent = verdict.Intent
				event.Good = verdict.Good
				event.IssueItems = verdict.Issues
			})
			if result.Session != "" {
				l.observeSession(agent, turn.spec, result.Session)
			}
			verdicts = append(verdicts, verdict)
		}
	}
	if firstFailure != nil {
		return nil, firstFailure
	}
	if batchErr != nil {
		return nil, batchErr
	}
	return verdicts, nil
}

// reviewerSessionKey keeps a reviewer session for a phase or a task. Phase
// review cadence has one review per phase, so it always keeps one conversation
// per phase.
func (l *lane) reviewerSessionKey(index int) string {
	if l.cadence() == config.CadencePhase {
		return fmt.Sprintf("reviewer-%d-p%d", index+1, l.cur().Phase)
	}
	if l.r.policy.ReviewerSession == "task" {
		return fmt.Sprintf("reviewer-%d-t%d", index+1, l.cur().Task)
	}
	return fmt.Sprintf("reviewer-%d-p%d", index+1, l.cur().Phase)
}

// clearTaskReviewerSessions drops task-scoped reviewer conversations once the
// task is approved, so state.json holds only active sessions.
func (l *lane) clearTaskReviewerSessions() {
	if l.cadence() == config.CadencePhase {
		return
	}
	if l.r.policy.ReviewerSession != "task" {
		return
	}
	suffix := fmt.Sprintf("-t%d", l.cur().Task)
	for key := range l.cur().Sessions {
		if strings.HasPrefix(key, "reviewer-") && strings.HasSuffix(key, suffix) {
			delete(l.cur().Sessions, key)
		}
	}
}

// callTimeoutError marks a turn the per-turn call timeout ended. A retry never
// retries one, because a hang more likely means a real problem than a hiccup.
type callTimeoutError struct {
	role    string
	timeout time.Duration
	hint    string
}

func (e *callTimeoutError) Error() string {
	return fmt.Sprintf("%s timed out after %s; %s", e.role, e.timeout, e.hint)
}

// openTurnLog opens the turn's transcript. A retry appends to the same file
// after a marker, so the whole attempt chain reads in order and the transcript
// hint still points at the last output.
func (l *lane) openTurnLog(spec turnSpec) (*os.File, error) {
	if spec.retry == 0 {
		return l.r.openLog(spec.logName)
	}
	file, err := l.r.openLogAppend(spec.logName)
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(file, "--- retry %d/%d ---\n", spec.retry, spec.retryOf); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// callHarness runs one adapter turn with a timeout and a transcript.
func (l *lane) callHarness(ctx context.Context, spec turnSpec, req harness.Request) (harness.Result, error) {
	return l.harnessCall(ctx, spec, req, spec.adapter.Run)
}

// harnessCall runs one harness call with a transcript, usage, and the turn's
// request file. Every call runs under the per-turn call timeout.
func (l *lane) harnessCall(
	ctx context.Context,
	spec turnSpec,
	req harness.Request,
	call func(context.Context, harness.Request) (harness.Result, error),
) (harness.Result, error) {
	logFile, err := l.openTurnLog(spec)
	if err != nil {
		return harness.Result{}, err
	}
	defer func() { _ = logFile.Close() }()

	turn, err := l.prepareTurnFiles(spec.logName)
	if err != nil {
		return harness.Result{}, err
	}
	req.Turn = turn
	req.Prompt = blockRequestPrompt(req.Prompt, turn.Block)
	narrate := narratorFor(spec.adapter, req.Dir)
	// A narrator is useful even without a display: it decodes streamed usage, so
	// plain mode and Herdr panes still get per-role token and cost totals.
	var live *logWriter
	if l.r.opts.Observer != nil || narrate != nil {
		live = &logWriter{
			runner:  l.r,
			lane:    l,
			role:    spec.role,
			agent:   spec.agent,
			spec:    spec.spec,
			narrate: narrate,
		}
		defer live.Flush()
	}
	switch {
	case l.r.opts.Observer != nil:
		// The observer renders the stream, so it replaces the terminal copy.
		req.Stdout = io.MultiWriter(logFile, live)
		req.Stderr = req.Stdout
	case spec.stream:
		stdout := []io.Writer{logFile, l.r.opts.Stdout}
		stderr := []io.Writer{logFile, l.r.opts.Stderr}
		if live != nil {
			stdout = append(stdout, live)
			stderr = append(stderr, live)
		}
		req.Stdout = io.MultiWriter(stdout...)
		req.Stderr = io.MultiWriter(stderr...)
	case live != nil:
		req.Stdout = io.MultiWriter(logFile, live)
		req.Stderr = req.Stdout
	default:
		req.Stdout = logFile
		req.Stderr = logFile
	}

	if step := req.Step.Kind; step != "" && !spec.batch {
		// Save the step before the turn so a board can show live work from the
		// state file alone. An empty step is a synthetic turn in a test, and a
		// reviewer batch already saved its shared step before it started.
		if err := l.saveStep(step); err != nil {
			return harness.Result{}, err
		}
	}

	callCtx := ctx
	if l.r.callTimeout > 0 {
		var cancel context.CancelFunc
		callCtx, cancel = context.WithTimeout(ctx, l.r.callTimeout)
		defer cancel()
	}
	turnStarted := l.r.opts.Now()
	result, runErr := call(callCtx, req)
	// The wall clock covers every turn, including harnesses that report no
	// token usage, so phase and agent timing stays accurate.
	l.addRoleDuration(spec.role, l.r.opts.Now().Sub(turnStarted))
	// A hosted runner reads its harness's own ledger and returns the turn's
	// delta, split by model plus the same spend as one sum. A headless adapter
	// streams its usage through the narrator and leaves both empty, so this fold
	// never counts a turn twice.
	if len(result.ByModel) > 0 {
		for _, entry := range result.ByModel {
			l.recordUsage(spec.role, spec.agent, spec.spec, entry)
		}
	} else if result.Usage != nil {
		l.recordUsage(spec.role, spec.agent, spec.spec, *result.Usage)
	}
	if len(result.Commands) > 0 {
		l.addCommands(spec.role, result.Commands)
	}
	if runErr != nil {
		if callCtx.Err() != nil && ctx.Err() == nil {
			return result, &callTimeoutError{
				role:    spec.role,
				timeout: l.r.callTimeout,
				hint:    l.transcriptHint(spec.logName),
			}
		}
		return result, fmt.Errorf("%s: %w; %s", spec.role, runErr, l.transcriptHint(spec.logName))
	}
	if result.ExitCode != 0 {
		return result, fmt.Errorf(
			"%s exited with code %d; %s",
			spec.role,
			result.ExitCode,
			l.transcriptHint(spec.logName),
		)
	}
	request, err := readBlockRequest(turn.Block)
	if err != nil {
		return result, fmt.Errorf("%s: %w", spec.role, err)
	}
	if request != nil {
		result.Blocked = true
		result.BlockRequest = request
	}
	return result, nil
}

// observeSession tells a display which harness conversation an agent uses.
func (l *lane) observeSession(agent int, role Role, session string) {
	if session == "" {
		return
	}
	l.observe(EventSession, func(event *Event) {
		event.Agent = agent
		event.AgentRole = role
		event.Session = session
		event.Dir = l.worktree.Dir
	})
}

// turnLogPath is the transcript file for one turn.
func (l *lane) turnLogPath(logName string) string {
	return filepath.Join(l.r.runs.Dir(l.runID()), logName)
}

// transcriptHint points a person at the turn's transcript and repeats the last
// output line. It runs only on a failed turn, so the read cost is paid once.
func (l *lane) transcriptHint(logName string) string {
	path := l.turnLogPath(logName)
	shown := path
	if rel, err := filepath.Rel(l.r.opts.ProjectDir, path); err == nil && !strings.HasPrefix(rel, "..") {
		shown = rel
	}
	content, err := os.ReadFile(path) //nolint:gosec // path is inside the run folder
	if err != nil {
		return "transcript: " + shown
	}
	var tail []string
	for line := range strings.SplitSeq(strings.TrimRight(string(content), "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		tail = append(tail, line)
		if len(tail) > 2 {
			tail = tail[1:]
		}
	}
	if len(tail) == 0 {
		return "transcript: " + shown
	}
	return fmt.Sprintf("%s (transcript: %s)", truncateRunes(strings.Join(tail, " · "), 240), shown)
}
