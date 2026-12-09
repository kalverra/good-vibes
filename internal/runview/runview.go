// Package runview builds one read-only view of a change's run for the status
// command, watch, the Herdr feed, and the dashboard. It reads the change store
// and the run store; it never changes a run.
package runview

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/orchestrate"
)

// CheckCanceled is a running check read while the run is not running. A gate
// cannot finish once its process is gone, so a reader calls the row canceled
// instead of showing it as running forever. It is never saved.
const CheckCanceled = "canceled"

// PhaseState is where one phase stands in a run: done, active, or queued.
type PhaseState string

// Phase states. A done phase is ticked or its lane landed, an active phase is
// being worked or partly done, and a queued phase has not started.
const (
	PhaseDone   PhaseState = "done"
	PhaseActive PhaseState = "active"
	PhaseQueued PhaseState = "queued"
)

// TaskState is where a task or phase-level activity stands.
type TaskState string

// Task and activity states. A done task is finished, a working task is the one
// a cursor is on, a review task is the one a reviewer or verify owns, and a
// queued task has not started.
const (
	TaskDone    TaskState = "done"
	TaskWorking TaskState = "working"
	TaskReview  TaskState = "review"
	TaskQueued  TaskState = "queued"
)

// View is one reading of a change and its run.
type View struct {
	Slug string
	// Run is the run being shown. It is nil when the change never ran.
	Run *orchestrate.Run
	// Change is the copy to show: the worktree copy while a run is unfinished,
	// and a done run's worktree copy only when it holds more ticks. It is nil
	// when no copy can be read.
	Change *change.Change
	// InRun is true when Change is the run worktree's copy.
	InRun bool
	// Ratings is the change's effective complexity and risk, empty per axis
	// when unrated.
	Ratings change.Ratings
	// TasksDone includes the approved tasks of a group's unlanded lanes.
	TasksDone  int
	TasksTotal int
	// ReviewsDone and ReviewsTotal count checkboxes in `## Reviews` when present.
	ReviewsDone  int
	ReviewsTotal int
	// Phases are in design order, plus any phase that only a lane names.
	Phases []Phase
	// Lanes are the current group's lanes in design order, or empty outside a
	// group.
	Lanes []Lane
	// Position is the run cursor with names from the design.
	Position Position
	// Pending is the role whose turn is blocked, qualified with -p<n> for a
	// lane.
	Pending string
	// Blocker is the resolved blocked turn: who needs a person and what they
	// must answer. It is nil for an older run that saved only Pending and a
	// stop reason.
	Blocker *Blocker
	// Hold is the first live blocked, question, or pre-check hold in lane order,
	// or the first live retry when no lane needs a person. A hold whose deadline
	// passed reads as a stop and is nil.
	Hold *Hold
	// Review is the newest phase or task verdict in the run folder.
	Review *Review
	// OpenFindings are the newest active review round's findings, from every
	// reviewer in that round. It is empty once the round approves.
	OpenFindings []ReviewFinding
	// Final is the final gate when the run saved a final lineup.
	Final *FinalGate
	// Usage is the run's active time, spend, and tokens.
	Usage orchestrate.Usage
	// InFlight is the run cursor's open usage window.
	InFlight orchestrate.Usage
	// Forecast is the saved conflict forecast for the newest checkpoint. It is
	// nil when no checkpoint would conflict with the base branch.
	Forecast *Forecast
	// Checks are the sequential cursor's last verify rows, with a running row
	// canceled when the run is not running and its elapsed time filled in.
	Checks []orchestrate.CheckState
	// Now is when the view read the run. Running check rows use it for the
	// time they have spent.
	Now time.Time
	// Problem is the first non-fatal read problem.
	Problem string
}

// Position is the run's next phase and task with the design's names.
type Position struct {
	Phase          int
	PhaseName      string
	Task           int
	TaskText       string
	Round          int
	MaxRounds      int
	MaxVerifyFails int
}

// Phase is one TODO phase and its progress.
type Phase struct {
	Number     int
	Name       string
	TasksDone  int
	TasksTotal int
	State      PhaseState
	Tasks      []Task
	// Activity is phase-level work no single task owns, such as a phase
	// review or handoff. It is nil when the phase has no such work.
	Activity *Activity
	// Usage is the phase's active time, spend, and tokens.
	Usage orchestrate.Usage
	// Lane is set when the phase runs as a lane in the current group.
	Lane *Lane
	// Cadence is when this phase's reviewers run: change, phase, or task.
	Cadence string
	// CadenceSource is where Cadence came from: edit, risk, config, or
	// suggested. Empty means the run's embedded default.
	CadenceSource string
	// CadenceReason explains a suggested cadence.
	CadenceReason string
	// Complexity is the phase's own complexity rating, empty when unrated.
	Complexity change.Level
	// ComplexityReason is the text after the phase's complexity level.
	ComplexityReason string
	// Risk is the phase's own risk rating, empty when unrated.
	Risk change.Level
	// RiskReason is the text after the phase's risk level.
	RiskReason string
	// Review is the newest phase, task, or handoff verdict for this phase.
	Review *Review
}

// FinalGate is the whole-change review after the last phase.
type FinalGate struct {
	// Stage is empty until the gate starts, then verify, fix, review, or
	// approved.
	Stage string
	// Round is the gate's current review/fix round.
	Round int
	// MaxRounds is the gate's round budget.
	MaxRounds int
	// State is queued before the gate starts, working or review while it runs,
	// and done once it passes.
	State         TaskState
	Reviewers     []orchestrate.Role
	ReviewersFrom string
	// Checks are the final verify's rows, one per configured check.
	Checks []orchestrate.CheckState
	// Review is the newest final-review-r<k>-<n>.md verdict, or a legacy
	// final-review-<n>.md verdict.
	Review *Review
}

// Task is one task in a phase.
type Task struct {
	// Number is the task's 1-based position across the whole change.
	Number int
	Text   string
	// Done is true when the copy ticks the task, or when an unlanded lane
	// approved it.
	Done bool
	// State is done, working, review, or queued. The binary decides it from
	// the run's saved step.
	State TaskState
	// Lane is the task's lane number in a parallel group, or 0 otherwise.
	Lane int
	// Round is set on the task a cursor points at.
	Round int
	// Blocked is true when the cursor's pending role waits on a person.
	Blocked bool
	Usage   orchestrate.Usage
}

// Activity is phase-level work no single task owns.
type Activity struct {
	// Kind is the saved step: phase-review, phase-fix, handoff,
	// handoff-review, or integrate.
	Kind string
	// State is working or review.
	State TaskState
	// Round is the cursor's review round.
	Round int
	// Blocked is true when the cursor's pending role waits on a person.
	Blocked bool
}

// Lane is one phase's position in a parallel group.
type Lane struct {
	Number         int
	Phase          int
	PhaseName      string
	Task           int
	TaskText       string
	Round          int
	MaxRounds      int
	Attempt        int
	VerifyFails    int
	TasksDone      int
	TasksTotal     int
	Status         string
	Verify         string
	Pending        string
	Blocker        *Blocker
	Worktree       string
	Landed         bool
	Review         *Review
	Usage          orchestrate.Usage
	InFlight       orchestrate.Usage
	MaxVerifyFails int
	// Checks are the lane cursor's last verify rows.
	Checks []orchestrate.CheckState
}

// Blocker is one resolved blocked turn. Role is qualified with -p<n> for a
// lane, Lane is that lane's number or 0 for the sequential lane, and Phase,
// Task, and Step come from the cursor that saved it. Hold is the saved hold on
// the same cursor, nil outside a hold.
type Blocker struct {
	Role     string
	Agent    string
	Question string
	Remedy   string
	Lane     int
	Phase    int
	Task     int
	Step     string
	Hold     *Hold
}

// Forecast is a saved conflict forecast: the files the newest checkpoint would
// conflict in if the run landed on the base branch's tip. An empty Conflicts
// list is not shown.
type Forecast struct {
	BaseBranch string
	BaseTip    string
	Conflicts  []string
	At         string
}

// Summary words the forecast for one warning line. It is empty when the
// forecast is clean.
func (f *Forecast) Summary() string {
	if f == nil || len(f.Conflicts) == 0 {
		return ""
	}
	branch := f.BaseBranch
	if branch == "" {
		branch = "the base branch"
	}
	files := strings.Join(f.Conflicts, ", ")
	if len(f.Conflicts) == 1 {
		return fmt.Sprintf("⚠ conflicts with %s in 1 file: %s", branch, files)
	}
	return fmt.Sprintf("⚠ conflicts with %s in %d files: %s", branch, len(f.Conflicts), files)
}

// Summary describes the blocked role for a heading: the qualified role plus
// the hosted agent when one exists. A view that says the role "needs you"
// appends that phrase to this line.
func (b *Blocker) Summary() string {
	if b == nil {
		return ""
	}
	return RoleSummary(b.Role, b.Agent)
}

// RoleSummary describes a role and its hosted agent for a view that keeps
// those two fields apart. An empty role reads as "a role".
func RoleSummary(role, agent string) string {
	if role == "" {
		role = "a role"
	}
	if agent != "" {
		role += " in Herdr agent " + agent
	}
	return role
}

// Next words the recovery step for the blocked role.
func (b *Blocker) Next() string {
	role := ""
	if b != nil {
		role = b.Role
	}
	return NextStep(role)
}

// NextStep words the recovery step for a role. A view that only saved the
// pending marker uses it without a blocker.
func NextStep(role string) string {
	noun := "the agent"
	switch {
	case strings.HasPrefix(role, "reviewer"):
		noun = "the reviewer"
	case strings.HasPrefix(role, "worker"):
		noun = "the worker"
	}
	return "Answer " + noun + ", then resume."
}

// OneLine collapses whitespace so a multi-line question or remedy stays on one
// row.
func OneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// Segment is a run of adjacent phases in the same state. An active phase is
// always its own segment.
type Segment struct {
	State      PhaseState
	First      int
	Last       int
	TasksDone  int
	TasksTotal int
	Unlanded   int
	Usage      orchestrate.Usage
	// Complexity is set only when every phase in the segment shares one
	// complexity rating.
	Complexity change.Level
	// ComplexityReason is the shared complexity reason, or empty when the
	// phases disagree.
	ComplexityReason string
	// Risk is set only when every phase in the segment shares one risk rating.
	Risk change.Level
	// RiskReason is the shared risk reason, or empty when the phases disagree.
	RiskReason string
}

// Load reads one change and its run once. An empty runID uses the newest run.
// A change that never ran returns a view with Run nil. It fails only when the
// run cannot be read or neither the change nor the run exists.
func Load(cfg config.Config, project, slug, runID string) (*View, error) {
	return LoadAt(cfg, project, slug, runID, time.Now())
}

// LoadAt is Load with an explicit clock. A caller that needs a fixed reading
// uses it to pin the elapsed time of a running check.
func LoadAt(cfg config.Config, project, slug, runID string, now time.Time) (*View, error) {
	runs := orchestrate.NewStore(project)
	var run *orchestrate.Run
	if runID == "" {
		latest, err := runs.Latest(slug)
		switch {
		case errors.Is(err, orchestrate.ErrNoRun):
		case err != nil:
			return nil, err
		default:
			run = latest
		}
	} else {
		loaded, err := runs.Load(runID)
		if err != nil {
			return nil, err
		}
		if slug != "" && loaded.Slug != slug {
			return nil, fmt.Errorf("run %s belongs to %q, not %q", loaded.ID, loaded.Slug, slug)
		}
		run = loaded
		slug = run.Slug
	}

	var main *change.Change
	if slug != "" {
		loaded, err := change.NewStore(cfg.ChangesDir(project)).Get(slug)
		switch {
		case err == nil:
			main = loaded
		case errors.Is(err, fs.ErrNotExist):
		default:
			return nil, err
		}
	}
	if main == nil && run == nil {
		return nil, fmt.Errorf("change %q has no folder and no run", slug)
	}
	shown := ChangeCopy(cfg, main, run)
	if shown == nil {
		shown = main
	}

	view := &View{
		Slug:   slug,
		Run:    run,
		Change: shown,
		Lanes:  []Lane{},
		Phases: []Phase{},
		Now:    now,
	}
	var runDir string
	if main != nil && shown != nil {
		view.InRun = shown.Dir != main.Dir
	}
	policy := orchestrate.PolicyFor(run, cfg)
	var reviews *reviewIndex
	if run != nil {
		runDir = runs.Dir(run.ID)
		reviews = newReviewIndex(runDir)
		view.Usage = run.Usage(orchestrate.RunScope())
		if run.InFlight != nil {
			view.InFlight = *run.InFlight
		}
		view.Pending = pendingRole(run)
		view.Blocker = resolveBlocker(run)
		if hold, blocker := resolveHold(run, now); hold != nil {
			// The live hold and its blocker come from the same cursor, so a
			// settling lane's leftover blocker never words another lane's wait.
			view.Hold = hold
			view.Blocker = blocker
		}
		view.Review = reviews.review()
		view.Forecast = forecastOf(run)
		view.Checks = checkRows(run.Checks, run.Status, runDir, now)
		view.Final = finalGateOf(policy, run, reviews, runDir, now)
	}
	view.Position = positionOf(policy, run, shown)
	view.fill(policy, shown, reviews, runDir, now)
	view.OpenFindings = openFindings(view, reviews)
	return view, nil
}

// ChangeCopy returns the copy of a change a reader shows for a run: the
// worktree copy while the run is running or stopped, and for a done run only
// when the worktree copy has more ticked tasks. Otherwise the main copy.
func ChangeCopy(cfg config.Config, main *change.Change, run *orchestrate.Run) *change.Change {
	if run == nil || run.Worktree == "" {
		return main
	}
	inRun, err := change.NewStore(cfg.ChangesDir(run.Worktree)).Get(run.Slug)
	if err != nil {
		return main
	}
	switch run.Status {
	case orchestrate.Running, orchestrate.Stopped:
		return inRun
	case orchestrate.Done:
		if moreDoneTasks(inRun, main) {
			return inRun
		}
	}
	return main
}

// fill reads the design copy and the run's lanes into the view.
func (v *View) fill(
	policy orchestrate.Policy,
	shown *change.Change,
	reviews *reviewIndex,
	runDir string,
	now time.Time,
) {
	design, err := loadDesign(shown)
	if err != nil {
		v.Problem = err.Error()
	}
	var todo *change.Todo
	if design != nil {
		if parsed, err := design.Todo(); err != nil {
			v.Problem = fmt.Sprintf("%s: %s", shown.DesignPath(), err.Error())
		} else {
			todo = parsed
		}
		if parsed := design.Reviews(); parsed != nil && parsed.Present {
			v.ReviewsDone, v.ReviewsTotal = parsed.Counts()
		}
	}
	var meta change.Meta
	if shown != nil {
		if proposal, err := shown.LoadProposal(); err == nil {
			meta = proposal.Meta
		}
	}
	v.Ratings = change.EffectiveRatings(todo, meta)
	if todo == nil {
		return
	}

	approved := map[int]orchestrate.Checkpoint{}
	if v.Run != nil {
		approved = v.Run.LaneApproved()
	}
	global := 0
	for _, phase := range todo.Phases {
		entry := Phase{
			Number: phase.Number,
			Name:   phase.Name,
			Tasks:  make([]Task, 0, len(phase.Tasks)),
		}
		taskNumbers := make([]int, 0, len(phase.Tasks))
		for _, task := range phase.Tasks {
			global++
			taskNumbers = append(taskNumbers, global)
			_, laneDone := approved[global]
			done := task.Done || laneDone
			state := TaskQueued
			if done {
				state = TaskDone
			}
			entry.Tasks = append(entry.Tasks, Task{
				Number: global,
				Text:   task.Text,
				Done:   done,
				State:  state,
				Usage:  v.usage(orchestrate.TaskScope(global)),
			})
			if done {
				entry.TasksDone++
			}
		}
		entry.TasksTotal = len(phase.Tasks)
		entry.Usage = v.usage(orchestrate.PhaseScope(phase.Number))
		entry.Cadence, entry.CadenceSource, entry.CadenceReason = savedCadence(v.Run, policy, phase.Number)
		entry.Complexity = phase.Complexity
		entry.ComplexityReason = phase.ComplexityReason
		entry.Risk = phase.Risk
		entry.RiskReason = phase.RiskReason
		if v.Run != nil {
			entry.Review = reviews.phaseReview(phase.Number, taskNumbers)
		}
		v.Phases = append(v.Phases, entry)
		v.TasksDone += entry.TasksDone
		v.TasksTotal += entry.TasksTotal
	}

	v.Lanes = v.buildLanes(policy, todo, reviews, runDir, now)
	// Add a phase that only a lane names, so a design edited mid-run still
	// shows the lane's saved position.
	for _, lane := range v.Lanes {
		if hasPhase(v.Phases, lane.Phase) {
			continue
		}
		cadence, source, reason := savedCadence(v.Run, policy, lane.Phase)
		entry := Phase{
			Number:        lane.Phase,
			Name:          lane.PhaseName,
			Tasks:         []Task{},
			Usage:         v.usage(orchestrate.PhaseScope(lane.Phase)),
			Cadence:       cadence,
			CadenceSource: source,
			CadenceReason: reason,
		}
		if v.Run != nil {
			entry.Review = reviews.phaseReview(lane.Phase, nil)
		}
		v.Phases = append(v.Phases, entry)
	}
	sort.SliceStable(v.Phases, func(i, j int) bool { return v.Phases[i].Number < v.Phases[j].Number })

	byPhase := make(map[int]int, len(v.Lanes))
	for i, lane := range v.Lanes {
		byPhase[lane.Phase] = i
	}
	for i := range v.Phases {
		if index, ok := byPhase[v.Phases[i].Number]; ok {
			v.Phases[i].Lane = &v.Lanes[index]
		}
		v.Phases[i].State = v.phaseState(v.Phases[i])
	}
	v.markWork()
}

// markWork marks the task or phase-level activity each cursor points at. Only a
// running or stopped run marks work; a finished run leaves every task done or
// queued.
func (v *View) markWork() {
	if v.Run == nil || v.Run.Status == orchestrate.Done {
		return
	}
	// The final gate owns its own state and runs no task.
	if v.Run.Gate != nil && v.Run.Gate.Stage != "" {
		return
	}
	if v.Run.Group == nil {
		v.markCursor(v.Run.Cursor, 0)
		return
	}
	// Inside a group the run cursor belongs to an integration turn, not a
	// task. Lane cursors carry the live task work.
	if activityKind(v.Run.Step) != "" {
		v.markCursor(v.Run.Cursor, 0)
	}
	for i, saved := range v.Run.Group.Lanes {
		if saved.Status != orchestrate.LaneRunning && saved.Status != orchestrate.LaneStopped {
			continue
		}
		v.markCursor(saved.Cursor, i+1)
	}
}

// markCursor applies one cursor to the phase or task it points at. Lane is 0
// for the sequential lane.
func (v *View) markCursor(cursor orchestrate.Cursor, lane int) {
	// Final gate and close-out turns have their own state; they never mark a
	// task.
	switch cursor.Step {
	case orchestrate.StepFinalFix, orchestrate.StepFinalReview, orchestrate.StepCloseout:
		return
	}
	if kind := activityKind(cursor.Step); kind != "" {
		phase := v.phaseAt(cursor.Phase)
		if phase == nil {
			return
		}
		phase.Activity = &Activity{
			Kind:    kind,
			State:   stateForStep(cursor.Step),
			Round:   cursor.Round,
			Blocked: cursor.Pending != "",
		}
		return
	}
	phase := v.phaseAt(cursor.Phase)
	if phase == nil || cursor.Task < 1 || cursor.Task > len(phase.Tasks) {
		return
	}
	task := &phase.Tasks[cursor.Task-1]
	if task.Done {
		return
	}
	task.State = stateForStep(cursor.Step)
	task.Lane = lane
	task.Round = cursor.Round
	task.Blocked = cursor.Pending != ""
}

// phaseAt returns a phase by number.
func (v *View) phaseAt(number int) *Phase {
	for i := range v.Phases {
		if v.Phases[i].Number == number {
			return &v.Phases[i]
		}
	}
	return nil
}

// activityKind returns the step when it is phase-level work no single task
// owns.
func activityKind(step string) string {
	switch step {
	case orchestrate.StepPhaseReview,
		orchestrate.StepPhaseFix,
		orchestrate.StepHandoff,
		orchestrate.StepHandoffReview,
		orchestrate.StepIntegrate:
		return step
	}
	return ""
}

// stateForStep maps a saved step to a task or activity state. Review steps and
// verify are review; every other step, including no step yet, is working.
func stateForStep(step string) TaskState {
	switch step {
	case orchestrate.StepTaskReview,
		orchestrate.StepPhaseReview,
		orchestrate.StepHandoffReview,
		orchestrate.StepVerify:
		return TaskReview
	}
	return TaskWorking
}

// buildLanes joins a group's saved lanes with the design copy and the run's
// usage. It returns an empty slice outside a group.
func (v *View) buildLanes(
	policy orchestrate.Policy,
	todo *change.Todo,
	reviews *reviewIndex,
	runDir string,
	now time.Time,
) []Lane {
	lanes := make([]Lane, 0)
	if v.Run == nil || v.Run.Group == nil {
		return lanes
	}
	for i, saved := range v.Run.Group.Lanes {
		lane := Lane{
			Number:         i + 1,
			Phase:          saved.Phase,
			Task:           saved.Task,
			Round:          saved.Round,
			MaxRounds:      policy.MaxRounds,
			Attempt:        saved.Attempt,
			VerifyFails:    saved.VerifyFails,
			MaxVerifyFails: policy.MaxVerifyFails,
			Status:         saved.Status,
			Verify:         saved.Verify,
			Pending:        saved.Pending,
			Blocker:        blockerOf(saved.Cursor, i+1),
			Landed:         v.Run.Group.Landed > i,
			Usage:          v.usage(orchestrate.LaneScope(i)),
			Checks:         checkRows(saved.Checks, v.Run.Status, runDir, now),
		}
		lane.TaskText = saved.TaskText
		if saved.InFlight != nil {
			lane.InFlight = *saved.InFlight
		}
		if saved.Status == "" {
			lane.Status = orchestrate.LanePending
		}
		if phase := findPhase(todo, saved.Phase); phase != nil {
			lane.PhaseName = phase.Name
			lane.TasksTotal = len(phase.Tasks)
			lane.TasksDone = v.phaseTasksDone(saved.Phase)
			if lane.TaskText == "" && saved.Task >= 1 && saved.Task <= len(phase.Tasks) {
				lane.TaskText = phase.Tasks[saved.Task-1].Text
			}
		}
		if lane.PhaseName == "" {
			lane.PhaseName = savedPhaseName(v.Run, saved.Phase)
		}
		if !lane.Landed {
			lane.Worktree = saved.Worktree
		}
		if v.Run != nil {
			lane.Review = reviews.laneReview(saved.Phase)
		}
		lanes = append(lanes, lane)
	}
	return lanes
}

// phaseTasksDone counts the done tasks in a design phase.
func (v *View) phaseTasksDone(number int) int {
	for _, phase := range v.Phases {
		if phase.Number == number {
			return phase.TasksDone
		}
	}
	return 0
}

// usage returns run usage for a scope, or zero when the change never ran.
func (v *View) usage(scope orchestrate.Scope) orchestrate.Usage {
	if v.Run == nil {
		return orchestrate.Usage{}
	}
	return v.Run.Usage(scope)
}

// phaseState classifies one phase for the phase stream.
func (v *View) phaseState(phase Phase) PhaseState {
	done, total := phase.TasksDone, phase.TasksTotal
	if phase.Lane != nil {
		if phase.Lane.Status == orchestrate.LaneDone {
			return PhaseDone
		}
		if total > 0 && done >= total {
			return PhaseDone
		}
		if phase.Lane.Status == orchestrate.LanePending && done == 0 {
			return PhaseQueued
		}
		return PhaseActive
	}
	if v.Run != nil && (v.Run.Status == orchestrate.Running || v.Run.Status == orchestrate.Stopped) &&
		v.Run.Phase == phase.Number {
		return PhaseActive
	}
	if total > 0 && done >= total {
		return PhaseDone
	}
	if done > 0 {
		return PhaseActive
	}
	return PhaseQueued
}

// Segments groups adjacent phases by state. A done or queued run of phases is
// one segment, and each active phase is its own.
func (v *View) Segments() []Segment {
	segments := make([]Segment, 0)
	for i := 0; i < len(v.Phases); {
		state := v.Phases[i].State
		end := i + 1
		if state != PhaseActive {
			for end < len(v.Phases) && v.Phases[end].State == state {
				end++
			}
		}
		segments = append(segments, segmentOf(v.Phases[i:end]))
		i = end
	}
	return segments
}

// segmentOf sums one run of phases into a segment.
func segmentOf(phases []Phase) Segment {
	segment := Segment{
		State: phases[0].State,
		First: phases[0].Number,
		Last:  phases[len(phases)-1].Number,
	}
	for _, phase := range phases {
		segment.TasksDone += phase.TasksDone
		segment.TasksTotal += phase.TasksTotal
		segment.Usage = segment.Usage.Add(phase.Usage)
		if phase.Lane != nil && !phase.Lane.Landed {
			segment.Unlanded++
		}
	}
	segment.Complexity, segment.ComplexityReason = sharedRating(phases, func(p Phase) (change.Level, string) {
		return p.Complexity, p.ComplexityReason
	})
	segment.Risk, segment.RiskReason = sharedRating(phases, func(p Phase) (change.Level, string) {
		return p.Risk, p.RiskReason
	})
	return segment
}

// sharedRating returns the level and reason when every phase in phases agrees
// on the level; reason is kept only when every phase also agrees on it.
func sharedRating(phases []Phase, pick func(Phase) (change.Level, string)) (change.Level, string) {
	level, reason := pick(phases[0])
	if level == "" {
		return "", ""
	}
	for _, phase := range phases[1:] {
		otherLevel, otherReason := pick(phase)
		if otherLevel != level {
			return "", ""
		}
		if otherReason != reason {
			reason = ""
		}
	}
	return level, reason
}

// Next returns the first unfinished task in phase order.
func (v *View) Next() (Phase, Task, bool) {
	for _, phase := range v.Phases {
		for _, task := range phase.Tasks {
			if !task.Done {
				return phase, task, true
			}
		}
	}
	return Phase{}, Task{}, false
}

// positionOf names the run cursor from the design copy.
func positionOf(policy orchestrate.Policy, run *orchestrate.Run, shown *change.Change) Position {
	if run == nil {
		return Position{}
	}
	position := Position{
		Phase:          run.Phase,
		Task:           run.Task,
		Round:          run.Round,
		MaxRounds:      policy.MaxRounds,
		MaxVerifyFails: policy.MaxVerifyFails,
	}
	if shown == nil {
		return position
	}
	design, err := shown.LoadDesign()
	if err != nil {
		return position
	}
	todo, err := design.Todo()
	if err != nil {
		return position
	}
	for _, phase := range todo.Phases {
		if phase.Number != run.Phase {
			continue
		}
		position.PhaseName = phase.Name
		if run.Task >= 1 && run.Task <= len(phase.Tasks) {
			position.TaskText = phase.Tasks[run.Task-1].Text
		}
		break
	}
	return position
}

// savedRoster returns a run's saved roster, or nil when the change never ran.
func savedRoster(run *orchestrate.Run) []orchestrate.PhaseLineup {
	if run == nil {
		return nil
	}
	return run.Roster
}

// savedCadence returns a phase's cadence and where it came from. A phase with
// no saved roster entry uses the run-wide cadence and no source.
func savedCadence(
	run *orchestrate.Run,
	policy orchestrate.Policy,
	phase int,
) (cadence, source, reason string) {
	if lineup, ok := orchestrate.FindLineup(savedRoster(run), phase); ok {
		return policy.PhaseCadence(savedRoster(run), phase),
			lineup.CadenceSource, lineup.CadenceReason
	}
	return policy.PhaseCadence(savedRoster(run), phase), "", ""
}

// forecastOf copies a run's saved conflict forecast. A clean forecast and an
// older run with no forecast return nil, so every view draws nothing.
func forecastOf(run *orchestrate.Run) *Forecast {
	if run == nil || run.Forecast == nil || len(run.Forecast.Conflicts) == 0 {
		return nil
	}
	return &Forecast{
		BaseBranch: run.BaseBranch,
		BaseTip:    run.Forecast.BaseTip,
		Conflicts:  append([]string(nil), run.Forecast.Conflicts...),
		At:         run.Forecast.At,
	}
}

// finalGateOf builds the final gate view. A run with no saved final lineup, or
// one whose gate has no verify and no reviewers, has no gate.
func finalGateOf(
	policy orchestrate.Policy,
	run *orchestrate.Run,
	reviews *reviewIndex,
	runDir string,
	now time.Time,
) *FinalGate {
	if run == nil || run.Final == nil {
		return nil
	}
	if len(run.Final.Reviewers) == 0 && policy.FinalVerify.Empty() && run.Gate == nil {
		return nil
	}
	gate := &FinalGate{
		MaxRounds:     policy.FinalMaxRounds,
		Reviewers:     append([]orchestrate.Role(nil), run.Final.Reviewers...),
		ReviewersFrom: run.Final.ReviewersFrom,
		State:         finalState(run),
		Review:        reviews.finalReview(),
	}
	if run.Gate != nil {
		gate.Stage = run.Gate.Stage
		gate.Round = run.Gate.Round
		gate.Checks = checkRows(run.Gate.Checks, run.Status, runDir, now)
	}
	return gate
}

// checkRows copies saved check rows for a reader. A running row is canceled
// when the run is not running, because no gate can finish it, and a running
// row keeps the time it has spent. Each row's log becomes an absolute path
// inside the run folder, so a view can name a file a person can open.
func checkRows(
	rows []orchestrate.CheckState,
	status orchestrate.Status,
	runDir string,
	now time.Time,
) []orchestrate.CheckState {
	if len(rows) == 0 {
		return nil
	}
	out := make([]orchestrate.CheckState, 0, len(rows))
	for _, row := range rows {
		if row.Log != "" && runDir != "" {
			row.Log = filepath.Join(runDir, row.Log)
		}
		if row.State == orchestrate.CheckRunning {
			if status != orchestrate.Running {
				row.State = CheckCanceled
			} else if started, err := time.Parse(time.RFC3339, row.StartedAt); err == nil &&
				!now.IsZero() {
				row.DurationMS = int64(max(now.Sub(started), 0) / time.Millisecond)
			}
		}
		out = append(out, row)
	}
	return out
}

// finalState maps the final gate's saved position to a task state. A finished
// run is done, an empty or unknown stage has not started, verify and review are
// review, and fix is working.
func finalState(run *orchestrate.Run) TaskState {
	if run.Status == orchestrate.Done {
		return TaskDone
	}
	if run.Gate == nil {
		return TaskQueued
	}
	switch run.Gate.Stage {
	case orchestrate.GateStageApproved:
		return TaskDone
	case orchestrate.GateStageVerify, orchestrate.GateStageReview:
		return TaskReview
	case orchestrate.GateStageFix, orchestrate.GateStageSync, orchestrate.GateStageResync:
		return TaskWorking
	default:
		return TaskQueued
	}
}

// pendingRole returns the blocked role. A parallel group saves pending on the
// lane, so the first pending lane stands in for the run, qualified with its
// phase.
func pendingRole(run *orchestrate.Run) string {
	if run == nil {
		return ""
	}
	if run.Pending != "" {
		return run.Pending
	}
	if run.Group == nil {
		return ""
	}
	for _, lane := range run.Group.Lanes {
		if lane.Pending == "" {
			continue
		}
		return QualifyRole(lane.Pending, lane.Phase)
	}
	return ""
}

// resolveBlocker returns the run-level blocked turn. The sequential cursor
// supplies it directly; in a group the first blocked lane in design order
// stands in for the run, matching the first stop that owns the run reason.
func resolveBlocker(run *orchestrate.Run) *Blocker {
	if run == nil {
		return nil
	}
	if blocker := blockerOf(run.Cursor, 0); blocker != nil {
		return blocker
	}
	if run.Group == nil {
		return nil
	}
	for i, lane := range run.Group.Lanes {
		if blocker := blockerOf(lane.Cursor, i+1); blocker != nil {
			return blocker
		}
	}
	return nil
}

// blockerOf copies one cursor's saved blocker into a view blocker, qualifying
// its role with the lane's phase.
func blockerOf(cursor orchestrate.Cursor, lane int) *Blocker {
	saved := cursor.Blocker
	if saved == nil {
		return nil
	}
	role := saved.Role
	if lane > 0 {
		role = QualifyRole(role, cursor.Phase)
	}
	return &Blocker{
		Role:     role,
		Agent:    saved.Agent,
		Question: saved.Question,
		Remedy:   saved.Remedy,
		Lane:     lane,
		Phase:    cursor.Phase,
		Task:     cursor.Task,
		Step:     cursor.Step,
		Hold:     holdFromSaved(cursor.Hold),
	}
}

// QualifyRole adds the lane's phase suffix once. A role that already carries
// the suffix is returned unchanged.
func QualifyRole(role string, phase int) string {
	suffix := fmt.Sprintf("-p%d", phase)
	if len(role) >= len(suffix) && role[len(role)-len(suffix):] == suffix {
		return role
	}
	return role + suffix
}

// loadDesign reads the copy's design file. A missing design is not an error.
func loadDesign(shown *change.Change) (*change.Design, error) {
	if shown == nil {
		return nil, nil
	}
	design, err := shown.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return design, nil
}

// moreDoneTasks reports whether the worktree copy has more ticked tasks than
// the main checkout shown.
func moreDoneTasks(worktree, main *change.Change) bool {
	inRun, ok := doneTasks(worktree)
	if !ok {
		return false
	}
	mainDone, mainOK := doneTasks(main)
	return !mainOK || inRun > mainDone
}

// doneTasks returns the number of ticked tasks in a change.
func doneTasks(ch *change.Change) (int, bool) {
	if ch == nil {
		return 0, false
	}
	design, err := ch.LoadDesign()
	if err != nil {
		return 0, false
	}
	todo, err := design.Todo()
	if err != nil {
		return 0, false
	}
	done, _ := todo.Counts()
	return done, true
}

// findPhase returns one design phase by number.
func findPhase(todo *change.Todo, number int) *change.Phase {
	if todo == nil {
		return nil
	}
	for i := range todo.Phases {
		if todo.Phases[i].Number == number {
			return &todo.Phases[i]
		}
	}
	return nil
}

// hasPhase reports whether a phase number is present.
func hasPhase(phases []Phase, number int) bool {
	for _, phase := range phases {
		if phase.Number == number {
			return true
		}
	}
	return false
}

// savedPhaseName finds a lane-only phase's name in the saved roster or its
// checkpoints.
func savedPhaseName(run *orchestrate.Run, phase int) string {
	if line, ok := orchestrate.FindLineup(run.Roster, phase); ok && line.PhaseName != "" {
		return line.PhaseName
	}
	for _, lane := range run.Group.Lanes {
		if lane.Phase != phase {
			continue
		}
		for _, checkpoint := range lane.Checkpoints {
			if checkpoint.PhaseName != "" {
				return checkpoint.PhaseName
			}
		}
	}
	return ""
}
