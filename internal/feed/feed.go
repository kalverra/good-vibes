// Package feed builds the machine-readable view of a project's changes and
// runs that the Herdr panel draws. It reads the change store and the run store
// through runview; it never changes a run.
package feed

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/docs"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/runview"
)

// Version is the feed schema version. It bumps on any breaking change, and the
// panel refuses a version it does not know.
const Version = 9

// Document is one reading of a project.
type Document struct {
	Version int      `json:"version"`
	Project string   `json:"project"`
	Changes []Change `json:"changes"`
}

// Change is one active change, its files, and its newest run.
type Change struct {
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Accepted   bool   `json:"accepted"`
	TasksDone  int    `json:"tasks_done"`
	TasksTotal int    `json:"tasks_total"`
	// Complexity is the change's effective complexity rating, empty when unrated.
	Complexity string `json:"complexity,omitempty"`
	// Risk is the change's effective risk rating, empty when unrated.
	Risk     string    `json:"risk,omitempty"`
	Phases   []Phase   `json:"phases"`
	Segments []Segment `json:"segments"`
	Files    Files     `json:"files"`
	Run      *Run      `json:"run"`
	// DependsOn lists the proposal's depends_on entries in order, read from the
	// main tree. It is empty, never null, when the change has none.
	DependsOn []Dependency `json:"depends_on"`
	// Waiting is true while any dependency is unmet, so implement would refuse
	// to start.
	Waiting bool `json:"waiting"`
	// Error reports why this change could not be read. The rest of the feed is
	// still usable.
	Error string `json:"error,omitempty"`
}

// Dependency is one depends_on entry. State is the change's status, done once
// it is closed, or not found.
type Dependency struct {
	Slug  string `json:"slug"`
	State string `json:"state"`
	Met   bool   `json:"met"`
}

// Phase is one TODO phase and its progress.
type Phase struct {
	Number     int    `json:"number"`
	Name       string `json:"name"`
	TasksDone  int    `json:"tasks_done"`
	TasksTotal int    `json:"tasks_total"`
	// State is done, active, or queued.
	State string `json:"state"`
	// Usage is the phase's active time, spend, and tokens. It is null when the
	// phase has no checkpointed or in-flight work.
	Usage *Usage `json:"usage,omitempty"`
	// CostPerTask is the phase's spend per finished task, or null when its
	// spend or finished tasks are unknown.
	CostPerTask *float64 `json:"cost_per_task,omitempty"`
	// Cadence is when this phase's reviewers run: change, phase, or task.
	Cadence string `json:"cadence,omitempty"`
	// CadenceSource is where Cadence came from: edit, risk, config, or
	// suggested. Empty means the run's embedded default.
	CadenceSource string `json:"cadence_source,omitempty"`
	// CadenceReason explains a suggested cadence.
	CadenceReason string `json:"cadence_reason,omitempty"`
	// Complexity is the phase's own complexity rating, empty when unrated.
	Complexity string `json:"complexity,omitempty"`
	// ComplexityReason is the text after the phase's complexity level.
	ComplexityReason string `json:"complexity_reason,omitempty"`
	// Risk is the phase's own risk rating, empty when unrated.
	Risk string `json:"risk,omitempty"`
	// RiskReason is the text after the phase's risk level.
	RiskReason string `json:"risk_reason,omitempty"`
	// ReviewLabel words the review timing for display, such as "final review"
	// or "review per phase". A change phase with no final reviewer reads
	// "no review".
	ReviewLabel string `json:"review_label,omitempty"`
	// Review is the newest phase, task, or handoff verdict for this phase.
	Review *Review `json:"review,omitempty"`
	// Tasks are the phase's tasks in design order, with the state the binary
	// decided for each.
	Tasks []Task `json:"tasks"`
	// Activity is phase-level work no single task owns, such as a phase review
	// or handoff. It is null when the phase has no such work.
	Activity *Activity `json:"activity"`
	// Roles is the phase's lineup with that phase's usage attached.
	Roles []Role `json:"roles"`
}

// Task is one task in a phase, with the state the binary decided.
type Task struct {
	// Number is the task's 1-based position across the whole change.
	Number int    `json:"number"`
	Text   string `json:"text"`
	// State is done, working, review, or queued.
	State string `json:"state"`
	// Lane is the task's lane number in a parallel group, or 0 outside one.
	Lane int `json:"lane,omitempty"`
	// Round is set on the task a cursor points at.
	Round int `json:"round,omitempty"`
	// Blocked is true when the cursor's pending role waits on a person.
	Blocked bool `json:"blocked,omitempty"`
	// Usage is the task's active time, spend, and tokens. It is omitted when
	// the task has no recorded usage.
	Usage *Usage `json:"usage,omitempty"`
}

// Activity is phase-level work no single task owns.
type Activity struct {
	// Kind is the saved step: phase-review, phase-fix, handoff,
	// handoff-review, or integrate.
	Kind string `json:"kind"`
	// State is working or review.
	State string `json:"state"`
	// Round is the cursor's review round.
	Round int `json:"round,omitempty"`
	// Blocked is true when the cursor's pending role waits on a person.
	Blocked bool `json:"blocked,omitempty"`
}

// Segment is a run of adjacent phases in one state. An active phase is always
// its own segment.
type Segment struct {
	State      string `json:"state"`
	First      int    `json:"first"`
	Last       int    `json:"last"`
	TasksDone  int    `json:"tasks_done"`
	TasksTotal int    `json:"tasks_total"`
	Unlanded   int    `json:"unlanded"`
	// Complexity is set only when every phase in the segment shares one rating.
	Complexity       string `json:"complexity,omitempty"`
	ComplexityReason string `json:"complexity_reason,omitempty"`
	// Risk is set only when every phase in the segment shares one rating.
	Risk       string `json:"risk,omitempty"`
	RiskReason string `json:"risk_reason,omitempty"`
	// Usage is the segment's summed active time, spend, and tokens. It is null
	// when every phase in the segment is empty.
	Usage *Usage `json:"usage,omitempty"`
}

// Files are the absolute paths the panel can open. Handoff is null until the
// change has one.
type Files struct {
	Proposal string  `json:"proposal"`
	Design   string  `json:"design"`
	Handoff  *string `json:"handoff"`
}

// Run is the newest run for a change. Its position and files come from the run
// the change should show: the run worktree while a run is unfinished.
type Run struct {
	ID string `json:"id"`
	// Project is the absolute project folder that owns the run. A board pins
	// itself to this project so it reads the same feed whatever space is
	// active.
	Project    string `json:"project"`
	Status     string `json:"status"`
	StopReason string `json:"stop_reason"`
	// Pending is the role whose turn was blocked, if any.
	Pending string `json:"pending"`
	// Blocker is the resolved blocked turn, or null when the run saved none.
	// It is additive; an older panel that does not know the field ignores it.
	Blocker *Blocker `json:"blocker,omitempty"`
	// Hold is the first live blocked, question, or pre-check hold in lane order,
	// or the first live retry when no lane needs a person. A retry saves no
	// blocker, so this field is the only wait the panel sees.
	Hold *Hold `json:"hold,omitempty"`
	// HoldExpired is true when a saved hold outlived its deadline, so the run
	// reads as stopped even though its status still says running.
	HoldExpired    bool    `json:"hold_expired,omitempty"`
	Phase          int     `json:"phase"`
	PhaseName      string  `json:"phase_name"`
	Task           int     `json:"task"`
	TaskText       string  `json:"task_text"`
	Round          int     `json:"round"`
	MaxRounds      int     `json:"max_rounds"`
	Attempt        int     `json:"attempt"`
	VerifyFails    int     `json:"verify_fails"`
	MaxVerifyFails int     `json:"max_verify_fails"`
	Verify         string  `json:"verify"`
	Review         *Review `json:"review"`
	// Checks are the sequential cursor's last verify rows.
	Checks         []Check `json:"checks"`
	Started        string  `json:"started"`
	Updated        string  `json:"updated"`
	ElapsedSeconds int64   `json:"elapsed_seconds"`
	Worktree       string  `json:"worktree"`
	Branch         string  `json:"branch"`
	// Usage is the run's active time, spend, and tokens across landed
	// checkpoints, unlanded lane checkpoints, and open in-flight windows.
	Usage Usage `json:"usage"`
	// CostPerTask is the run's spend per finished task, or null when its spend
	// or finished tasks are unknown.
	CostPerTask *float64 `json:"cost_per_task,omitempty"`
	// Terminal is the Herdr desktop app terminal the run last reported from,
	// or null outside the app.
	Terminal *string `json:"terminal"`
	// Wall is the Herdr space and tab that holds the run's agents, or null
	// outside the app and when the wall could not be opened.
	Wall *Wall `json:"wall"`
	// Resume is the exact command that continues the run.
	Resume string `json:"resume"`
	// AcceptFindings is the exact command that accepts a spent final gate's
	// open findings as follow-ups. It is empty unless that remedy applies.
	AcceptFindings string `json:"accept_findings,omitempty"`
	// Roles is one entry per agent slot. Role is always the base role; Team is
	// the lane's phase marker (p3) in a parallel group and empty otherwise.
	Roles []Role `json:"roles"`
	// Lanes is one entry per phase in a parallel group, in design order. It is
	// empty when the run is not in a group.
	Lanes []Lane `json:"lanes"`
	// Final is the whole-change gate, or null when the run saved no final
	// lineup.
	Final *FinalGate `json:"final"`
	// Forecast is the saved conflict forecast for the newest checkpoint, or
	// null when the checkpoint is clean or the run saved none.
	Forecast *Forecast `json:"forecast,omitempty"`
}

// Forecast is the saved conflict forecast for the newest checkpoint.
type Forecast struct {
	BaseBranch string   `json:"base_branch"`
	BaseTip    string   `json:"base_tip"`
	Conflicts  []string `json:"conflicts"`
	// Summary words the warning for the panel, such as
	// "⚠ conflicts with main in 2 files: a.go, b.go".
	Summary string `json:"summary"`
	At      string `json:"at"`
}

// FinalGate is the whole-change review after the last phase.
type FinalGate struct {
	// Stage is empty until the gate starts, then verify, fix, review, or
	// approved.
	Stage string `json:"stage"`
	// State is queued before the gate starts, working or review while it runs,
	// and done once it passes.
	State         string  `json:"state"`
	Reviewers     []Role  `json:"reviewers"`
	ReviewersFrom string  `json:"reviewers_from,omitempty"`
	Review        *Review `json:"review"`
	// Checks are the final verify's rows.
	Checks []Check `json:"checks"`
}

// Wall is the Herdr space and tab that make up a run's wall. RunTab means the
// wall shares the run terminal's tab, so the panel owns no space for it.
type Wall struct {
	Space  string `json:"space"`
	Tab    string `json:"tab"`
	RunTab bool   `json:"run_tab,omitempty"`
}

// Check is one verify check's row. Log is the absolute path of the verify log
// that holds its output.
type Check struct {
	Name            string `json:"name"`
	State           string `json:"state"`
	DurationSeconds int64  `json:"duration_seconds"`
	Tail            string `json:"tail,omitempty"`
	Log             string `json:"log,omitempty"`
	// Reused is true when the gate took the pass from the run's check store.
	Reused bool `json:"reused,omitempty"`
	// ReusedFrom names the source of a reused pass, such as "gate".
	ReusedFrom string `json:"reused_from,omitempty"`
}

// Blocker is one resolved blocked turn: who needs a person, where their agent
// is, and what to answer. Lane is 1-based in a parallel group and 0 for the
// sequential lane. Role is qualified with the lane's phase. Hold is the lane's
// saved hold, or nil when the turn stopped instead of waiting.
type Blocker struct {
	Role     string `json:"role"`
	Agent    string `json:"agent,omitempty"`
	Question string `json:"question,omitempty"`
	Remedy   string `json:"remedy,omitempty"`
	Lane     int    `json:"lane,omitempty"`
	Phase    int    `json:"phase"`
	Task     int    `json:"task"`
	Step     string `json:"step,omitempty"`
	Hold     *Hold  `json:"hold,omitempty"`
}

// Hold is one lane waiting in place instead of stopping. Kind is blocked,
// question, pre-check, or retry. Since and Until are RFC 3339 times, Try and Of
// name a retry's place in its budget, and Check names a pre-check's failing
// check. On the run-level hold, Lane and Role name the cursor that owns it, so a
// reader never pairs it with another lane's blocker.
type Hold struct {
	Kind  string `json:"kind"`
	Since string `json:"since"`
	Until string `json:"until"`
	Try   int    `json:"try,omitempty"`
	Of    int    `json:"of,omitempty"`
	Check string `json:"check,omitempty"`
	Lane  int    `json:"lane,omitempty"`
	Role  string `json:"role,omitempty"`
}

// Lane is one phase's saved position in a parallel group. Worktree is empty
// once the lane has landed, because landing removes its worktree.
type Lane struct {
	Number         int    `json:"number"`
	Team           string `json:"team"`
	Phase          int    `json:"phase"`
	PhaseName      string `json:"phase_name"`
	Task           int    `json:"task"`
	TasksDone      int    `json:"tasks_done"`
	TasksTotal     int    `json:"tasks_total"`
	TaskText       string `json:"task_text"`
	Round          int    `json:"round"`
	MaxRounds      int    `json:"max_rounds"`
	Attempt        int    `json:"attempt"`
	VerifyFails    int    `json:"verify_fails"`
	MaxVerifyFails int    `json:"max_verify_fails"`
	Status         string `json:"status"`
	Verify         string `json:"verify"`
	Pending        string `json:"pending"`
	// Blocker is this lane's resolved blocked turn, or null.
	Blocker  *Blocker `json:"blocker,omitempty"`
	Worktree string   `json:"worktree"`
	Landed   bool     `json:"landed"`
	// Checks are the lane cursor's last verify rows.
	Checks []Check `json:"checks"`
	// Usage is the lane's active time, spend, and tokens. It is null when the
	// lane has no checkpointed or in-flight work.
	Usage *Usage `json:"usage,omitempty"`
	// Review is the newest review or handoff verdict for this lane's phase.
	Review *Review `json:"review,omitempty"`
	// Roles is the lane's lineup with that phase's usage attached.
	Roles []Role `json:"roles"`
}

// Usage is active time, spend, and token use for a run, phase, lane, role, or
// segment.
type Usage struct {
	DurationSeconds int64   `json:"duration_seconds"`
	CostUSD         float64 `json:"cost_usd"`
	HasCost         bool    `json:"has_cost"`
	InputTokens     int     `json:"input_tokens"`
	// FreshInputTokens is the input the harness did not read from or write to
	// its cache.
	FreshInputTokens int `json:"fresh_input_tokens"`
	OutputTokens     int `json:"output_tokens"`
	CacheReadTokens  int `json:"cache_read_tokens"`
	CacheWriteTokens int `json:"cache_write_tokens"`
	// CacheHitRate is the cache-read fraction of input tokens, or null when the
	// usage has no input.
	CacheHitRate *float64 `json:"cache_hit_rate"`
	// Models lists per-model usage in spend order. It is omitted when the usage
	// records no model.
	Models []ModelUsage `json:"models,omitempty"`
}

// ModelUsage is one model's tokens and spend inside a usage block. HasCost is
// false when the model's spend is unknown, so a view shows a missing price
// instead of zero.
type ModelUsage struct {
	Model            string  `json:"model"`
	InputTokens      int     `json:"input_tokens"`
	FreshInputTokens int     `json:"fresh_input_tokens"`
	CacheReadTokens  int     `json:"cache_read_tokens"`
	CacheWriteTokens int     `json:"cache_write_tokens"`
	OutputTokens     int     `json:"output_tokens"`
	CostUSD          float64 `json:"cost_usd"`
	HasCost          bool    `json:"has_cost"`
}

// Review is the newest reviewer verdict in the run folder.
type Review struct {
	Reviewer string `json:"reviewer"`
	Verdict  string `json:"verdict"`
	// Intent summarizes what the change does and whether it matches the design.
	Intent string `json:"intent"`
	// Good names patterns or decisions worth keeping.
	Good []string `json:"good"`
	// Issues counts the findings the worker must fix.
	Issues int    `json:"issues"`
	File   string `json:"file"`
}

// Role is one agent slot in the run's lineup.
type Role struct {
	Role    string `json:"role"`
	Harness string `json:"harness"`
	Model   string `json:"model"`
	Team    string `json:"team"`
	// Usage is this role's time, spend, and tokens: run-wide on Run.Roles and
	// phase-scoped on Phase.Roles and Lane.Roles. It is null when the role has
	// no recorded usage.
	Usage *Usage `json:"usage,omitempty"`
	// CostShare and TimeShare are this role's fraction of the summed role spend
	// and time. They are null when the role has no recorded usage.
	CostShare *float64 `json:"cost_share,omitempty"`
	TimeShare *float64 `json:"time_share,omitempty"`
}

// Build reads every active change, or just one when slug is set. A change that
// cannot be read carries its error and does not fail the document.
func Build(cfg config.Config, projectDir, slug string) (*Document, error) {
	project, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, fmt.Errorf("resolve project: %w", err)
	}
	store := change.NewStore(cfg.ChangesDir(project))
	decisions, _ := docs.DecisionsFor(cfg, project)
	dependencies := change.NewDependencies(store, decisions)
	var changes []*change.Change
	if slug != "" {
		ch, err := store.Get(slug)
		if err != nil {
			return nil, err
		}
		changes = []*change.Change{ch}
	} else {
		changes, err = store.List()
		if err != nil {
			return nil, err
		}
	}

	document := &Document{
		Version: Version,
		Project: project,
		Changes: make([]Change, 0, len(changes)),
	}
	for _, ch := range changes {
		document.Changes = append(document.Changes, buildChange(cfg, project, dependencies, ch))
	}
	return document, nil
}

// buildChange reads one change and its newest run once.
func buildChange(cfg config.Config, project string, dependencies change.Dependencies, ch *change.Change) Change {
	entry := Change{
		Slug:      ch.Slug,
		Phases:    []Phase{},
		Segments:  []Segment{},
		DependsOn: []Dependency{},
		Files: Files{
			Proposal: ch.ProposalPath(),
			Design:   ch.DesignPath(),
		},
	}

	view, err := runview.Load(cfg, project, ch.Slug, "")
	if err != nil {
		setError(&entry, err)
		view = &runview.View{Slug: ch.Slug, Change: ch}
	}
	display := view.Change
	if display == nil {
		display = ch
	}
	entry.Files = Files{
		Proposal: display.ProposalPath(),
		Design:   display.DesignPath(),
	}

	proposal, err := display.LoadProposal()
	if err != nil {
		setError(&entry, err)
	} else {
		entry.Status = string(proposal.Meta.Status)
		entry.Accepted = proposal.Meta.Status != change.StatusProposed &&
			proposal.Meta.Status != change.StatusRejected
		entry.Title = markdown.Title(proposal.Body)
	}

	if err := addDependencies(&entry, dependencies, ch); err != nil {
		setError(&entry, err)
	}

	if view.Problem != "" {
		setError(&entry, fmt.Errorf("%s", view.Problem))
	}
	entry.TasksDone = view.TasksDone
	entry.TasksTotal = view.TasksTotal
	entry.Complexity = string(view.Ratings.Complexity)
	entry.Risk = string(view.Ratings.Risk)
	entry.Phases = phases(cfg, view)
	entry.Segments = segments(view)

	if handoff, err := display.LatestHandoff(); err != nil {
		setError(&entry, err)
	} else if handoff != nil {
		path := handoff.Path
		entry.Files.Handoff = &path
	}

	if view.Run != nil {
		entry.Run = buildRun(cfg, project, ch.Slug, view)
	}
	return entry
}

// addDependencies resolves the main copy's depends_on list, the same list the
// implement gate reads, even when the panel shows a run worktree's copy.
func addDependencies(entry *Change, dependencies change.Dependencies, ch *change.Change) error {
	proposal, err := ch.LoadProposal()
	if err != nil {
		return err
	}
	resolved, err := dependencies.Resolve(proposal.Meta)
	if err != nil {
		return err
	}
	for _, dep := range resolved {
		entry.DependsOn = append(entry.DependsOn, Dependency{Slug: dep.Slug, State: dep.State(), Met: dep.Met()})
		entry.Waiting = entry.Waiting || !dep.Met()
	}
	return nil
}

// phases maps a run view's phases onto the wire. A lane-only phase appears here
// too, so the panel does not have to merge lanes into phases.
func phases(cfg config.Config, view *runview.View) []Phase {
	out := make([]Phase, 0, len(view.Phases))
	hasFinalReviewers := view.Final != nil && len(view.Final.Reviewers) > 0
	for _, phase := range view.Phases {
		roles := []Role{}
		hasReviewers := hasFinalReviewers
		if view.Run != nil {
			roles = withRoleUsage(phaseRoleEntries(cfg, view.Run, phase.Number), phase.Usage.Roles)
		} else if phase.Cadence == "" || phase.Cadence == config.CadenceChange {
			// A change that has not run still shows what its config would do:
			// the run's reviewers become the final gate's fallback.
			hasReviewers = hasReviewers || len(cfg.Implement.Reviewers) > 0
		}
		entry := Phase{
			Number:           phase.Number,
			Name:             phase.Name,
			TasksDone:        phase.TasksDone,
			TasksTotal:       phase.TasksTotal,
			State:            string(phase.State),
			Cadence:          phase.Cadence,
			CadenceSource:    phase.CadenceSource,
			CadenceReason:    phase.CadenceReason,
			Complexity:       string(phase.Complexity),
			ComplexityReason: phase.ComplexityReason,
			Risk:             string(phase.Risk),
			RiskReason:       phase.RiskReason,
			ReviewLabel:      orchestrate.ReviewLabel(phase.Cadence, hasReviewers),
			Review:           reviewFromView(phase.Review),
			Usage:            wireUsage(phase.Usage),
			Tasks:            tasksFromView(phase.Tasks),
			Activity:         activityFromView(phase.Activity),
			Roles:            roles,
		}
		if perTask, ok := orchestrate.CostPerTask(phase.Usage, phase.TasksDone); ok {
			entry.CostPerTask = &perTask
		}
		out = append(out, entry)
	}
	return out
}

// tasksFromView maps a phase's tasks onto the wire, with the state the binary
// decided for each.
func tasksFromView(tasks []runview.Task) []Task {
	out := make([]Task, 0, len(tasks))
	for _, task := range tasks {
		out = append(out, Task{
			Number:  task.Number,
			Text:    task.Text,
			State:   string(task.State),
			Lane:    task.Lane,
			Round:   task.Round,
			Blocked: task.Blocked,
			Usage:   wireUsage(task.Usage),
		})
	}
	return out
}

// activityFromView maps a phase's phase-level work onto the wire. It returns
// nil when the phase has none.
func activityFromView(activity *runview.Activity) *Activity {
	if activity == nil {
		return nil
	}
	return &Activity{
		Kind:    activity.Kind,
		State:   string(activity.State),
		Round:   activity.Round,
		Blocked: activity.Blocked,
	}
}

// segments maps a run view's segments onto the wire.
func segments(view *runview.View) []Segment {
	out := make([]Segment, 0, len(view.Phases))
	for _, segment := range view.Segments() {
		out = append(out, Segment{
			State:            string(segment.State),
			First:            segment.First,
			Last:             segment.Last,
			TasksDone:        segment.TasksDone,
			TasksTotal:       segment.TasksTotal,
			Unlanded:         segment.Unlanded,
			Complexity:       string(segment.Complexity),
			ComplexityReason: segment.ComplexityReason,
			Risk:             string(segment.Risk),
			RiskReason:       segment.RiskReason,
			Usage:            wireUsage(segment.Usage),
		})
	}
	return out
}

// buildRun fills the fields the run record owns and joins it with the view.
func buildRun(cfg config.Config, project, slug string, view *runview.View) *Run {
	run := view.Run
	position := view.Position
	var runWire Usage
	if wire := wireUsage(view.Usage); wire != nil {
		runWire = *wire
	}
	entry := &Run{
		ID:             run.ID,
		Project:        project,
		Status:         string(run.Status),
		StopReason:     run.StopReason,
		Pending:        view.Pending,
		Blocker:        blockerFromView(view.Blocker),
		Hold:           runHoldFromView(view.Hold, view.Blocker),
		HoldExpired:    view.HoldExpired(view.Now),
		Phase:          position.Phase,
		PhaseName:      position.PhaseName,
		Task:           position.Task,
		TaskText:       position.TaskText,
		Round:          position.Round,
		MaxRounds:      position.MaxRounds,
		Attempt:        run.Attempt,
		VerifyFails:    run.VerifyFails,
		MaxVerifyFails: position.MaxVerifyFails,
		Verify:         run.Verify,
		Checks:         checksFromView(view.Checks),
		Started:        run.Started,
		Updated:        run.Updated,
		ElapsedSeconds: elapsedSeconds(run),
		Worktree:       run.Worktree,
		Branch:         run.Branch,
		Usage:          runWire,
		Resume:         fmt.Sprintf("good-vibes implement %s --run %s", slug, run.ID),
		AcceptFindings: acceptFindingsCommand(slug, run, view.Final),
		Roles:          withRoleUsage(roles(cfg, run), view.Usage.Roles),
		Lanes:          buildLanes(cfg, run, view),
		Forecast:       forecastFromView(view.Forecast),
	}
	if run.Terminal != "" {
		terminal := run.Terminal
		entry.Terminal = &terminal
	}
	if run.Wall != nil {
		entry.Wall = &Wall{
			Space:  run.Wall.Space,
			Tab:    run.Wall.Tab,
			RunTab: run.Wall.RunTab,
		}
	}
	entry.Review = reviewFromView(view.Review)
	entry.Final = finalGateFromView(cfg, view.Final)
	if perTask, ok := orchestrate.CostPerTask(view.Usage, view.TasksDone); ok {
		entry.CostPerTask = &perTask
	}
	return entry
}

// acceptFindingsCommand names the command that accepts a spent final gate's
// open findings as follow-ups. It is empty unless the run stopped with the
// final review budget spent and findings still open.
func acceptFindingsCommand(slug string, run *orchestrate.Run, final *runview.FinalGate) string {
	if run == nil || run.Status != orchestrate.Stopped || run.Gate == nil || final == nil {
		return ""
	}
	if run.Gate.Stage == orchestrate.GateStageApproved || len(run.Gate.Findings) == 0 {
		return ""
	}
	if run.Gate.Round <= final.MaxRounds {
		return ""
	}
	return fmt.Sprintf("good-vibes implement %s --run %s --accept-findings", slug, run.ID)
}

// finalGateFromView converts a run view's final gate to the wire. The
// reviewers use the same slot shape as the run's other agents.
func finalGateFromView(cfg config.Config, gate *runview.FinalGate) *FinalGate {
	if gate == nil {
		return nil
	}
	return &FinalGate{
		Stage:         gate.Stage,
		State:         string(gate.State),
		Reviewers:     reviewerEntries(cfg, gate.Reviewers, ""),
		ReviewersFrom: gate.ReviewersFrom,
		Review:        reviewFromView(gate.Review),
		Checks:        checksFromView(gate.Checks),
	}
}

// checksFromView maps check rows onto the wire. A running row's elapsed time
// arrives from the view in milliseconds and leaves in whole seconds.
func checksFromView(rows []orchestrate.CheckState) []Check {
	out := make([]Check, 0, len(rows))
	for _, row := range rows {
		out = append(out, Check{
			Name:            row.Name,
			State:           row.State,
			DurationSeconds: row.DurationMS / 1000,
			Tail:            row.Tail,
			Log:             row.Log,
			Reused:          row.Reused,
			ReusedFrom:      row.ReusedFrom,
		})
	}
	return out
}

// buildLanes joins the view's lanes with each phase's lineup. It returns an
// empty slice outside a group.
func buildLanes(cfg config.Config, run *orchestrate.Run, view *runview.View) []Lane {
	lanes := make([]Lane, 0, len(view.Lanes))
	for _, seen := range view.Lanes {
		lanes = append(lanes, Lane{
			Number:         seen.Number,
			Team:           fmt.Sprintf("p%d", seen.Phase),
			Phase:          seen.Phase,
			PhaseName:      seen.PhaseName,
			Task:           seen.Task,
			TasksDone:      seen.TasksDone,
			TasksTotal:     seen.TasksTotal,
			TaskText:       seen.TaskText,
			Round:          seen.Round,
			MaxRounds:      seen.MaxRounds,
			Attempt:        seen.Attempt,
			VerifyFails:    seen.VerifyFails,
			MaxVerifyFails: seen.MaxVerifyFails,
			Status:         seen.Status,
			Verify:         seen.Verify,
			Pending:        seen.Pending,
			Blocker:        blockerFromView(seen.Blocker),
			Worktree:       seen.Worktree,
			Landed:         seen.Landed,
			Checks:         checksFromView(seen.Checks),
			Usage:          wireUsage(seen.Usage),
			Review:         reviewFromView(seen.Review),
			Roles: withRoleUsage(
				phaseRoleEntries(cfg, run, seen.Phase),
				seen.Usage.Roles,
			),
		})
	}
	return lanes
}

// forecastFromView converts a view forecast to the wire. It returns nil for a
// clean forecast, so the panel draws nothing.
func forecastFromView(forecast *runview.Forecast) *Forecast {
	if forecast == nil {
		return nil
	}
	return &Forecast{
		BaseBranch: forecast.BaseBranch,
		BaseTip:    forecast.BaseTip,
		Conflicts:  append([]string{}, forecast.Conflicts...),
		Summary:    forecast.Summary(),
		At:         forecast.At,
	}
}

// blockerFromView converts a resolved view blocker to the wire. It returns nil
// when the run saved no blocker, so an older run's JSON stays unchanged.
func blockerFromView(blocker *runview.Blocker) *Blocker {
	if blocker == nil {
		return nil
	}
	return &Blocker{
		Role:     blocker.Role,
		Agent:    blocker.Agent,
		Question: blocker.Question,
		Remedy:   blocker.Remedy,
		Lane:     blocker.Lane,
		Phase:    blocker.Phase,
		Task:     blocker.Task,
		Step:     blocker.Step,
		Hold:     holdFromView(blocker.Hold),
	}
}

// holdFromView converts a view hold to the wire, keeping its times as RFC 3339
// strings. It returns nil when the run saved no hold.
func holdFromView(hold *runview.Hold) *Hold {
	if hold == nil {
		return nil
	}
	return &Hold{
		Kind:  hold.Kind,
		Since: hold.Since.Format(time.RFC3339),
		Until: hold.Until.Format(time.RFC3339),
		Try:   hold.Try,
		Of:    hold.Of,
		Check: hold.Check,
	}
}

// runHoldFromView converts the run-level hold and adds the lane and role of the
// cursor that owns it. A retry saves no blocker, so its owner stays empty and a
// reader words it from the hold alone.
func runHoldFromView(hold *runview.Hold, blocker *runview.Blocker) *Hold {
	wire := holdFromView(hold)
	if wire == nil || blocker == nil {
		return wire
	}
	wire.Lane = blocker.Lane
	wire.Role = blocker.Role
	return wire
}

// wireUsage converts an orchestrate.Usage to a feed wire block. It returns nil
// when the usage is empty.
func wireUsage(u orchestrate.Usage) *Usage {
	if u.Empty() {
		return nil
	}
	out := &Usage{
		DurationSeconds:  u.DurationMS / 1000,
		CostUSD:          u.CostUSD,
		HasCost:          u.HasCost,
		InputTokens:      u.InputTokens,
		FreshInputTokens: u.FreshInput(),
		OutputTokens:     u.OutputTokens,
		CacheReadTokens:  u.CacheReadTokens,
		CacheWriteTokens: u.CacheWriteTokens,
	}
	if rate, ok := u.CacheHitRate(); ok {
		out.CacheHitRate = &rate
	}
	if models := u.ModelsByCost(); len(models) > 0 {
		out.Models = make([]ModelUsage, 0, len(models))
		for _, model := range models {
			out.Models = append(out.Models, ModelUsage{
				Model:            model.Model,
				InputTokens:      model.Usage.InputTokens,
				FreshInputTokens: model.Usage.FreshInput(),
				CacheReadTokens:  model.Usage.CacheReadTokens,
				CacheWriteTokens: model.Usage.CacheWriteTokens,
				OutputTokens:     model.Usage.OutputTokens,
				CostUSD:          model.Usage.CostUSD,
				HasCost:          model.Usage.HasCost,
			})
		}
	}
	return out
}

// withRoleUsage attaches the matching usage block and its share of the role
// spend and time to each lineup entry.
func withRoleUsage(entries []Role, usage map[string]orchestrate.Usage) []Role {
	shares := orchestrate.Usage{Roles: usage}.RoleShares()
	out := make([]Role, 0, len(entries))
	for _, entry := range entries {
		if role, ok := usage[entry.Role]; ok {
			entry.Usage = wireUsage(role)
			if share, ok := shares[entry.Role]; ok {
				cost, shareTime := share.Cost, share.Time
				entry.CostShare = &cost
				entry.TimeShare = &shareTime
			}
		}
		out = append(out, entry)
	}
	return out
}

// phaseRoleEntries lists a phase's lineup. A phase that runs as a parallel lane
// marks its entries with the lane's team so the same role name in two lanes
// stays apart.
func phaseRoleEntries(cfg config.Config, run *orchestrate.Run, phase int) []Role {
	if lineup, ok := orchestrate.FindLineup(run.Roster, phase); ok {
		return roleEntries(cfg, lineup.Roles(0), laneTeam(run, phase))
	}
	if run.Roles != nil {
		return roleEntries(cfg, *run.Roles, laneTeam(run, phase))
	}
	return []Role{}
}

// laneTeam returns p<phase> when the phase runs as a lane in the current group.
func laneTeam(run *orchestrate.Run, phase int) string {
	if run.Group == nil {
		return ""
	}
	for _, lane := range run.Group.Lanes {
		if lane.Phase == phase {
			return fmt.Sprintf("p%d", phase)
		}
	}
	return ""
}

// reviewFromView converts a view verdict to a feed verdict.
func reviewFromView(review *runview.Review) *Review {
	if review == nil {
		return nil
	}
	good := review.Good
	if good == nil {
		good = []string{}
	}
	return &Review{
		Reviewer: review.Reviewer,
		Verdict:  review.Verdict,
		Intent:   review.Intent,
		Good:     good,
		Issues:   review.Issues,
		File:     review.Path,
	}
}

// roles lists the run's agent slots. A parallel group uses each lane's planned
// lineup and marks it with that lane's phase, so two teams with the same lineup
// stay apart.
func roles(cfg config.Config, run *orchestrate.Run) []Role {
	entries := make([]Role, 0)
	if run.Group != nil {
		for _, lane := range run.Group.Lanes {
			team := fmt.Sprintf("p%d", lane.Phase)
			if lineup, ok := orchestrate.FindLineup(run.Roster, lane.Phase); ok {
				entries = append(entries, roleEntries(cfg, lineup.Roles(0), team)...)
				continue
			}
			if run.Roles != nil {
				entries = append(entries, roleEntries(cfg, *run.Roles, team)...)
			}
		}
		return entries
	}
	if run.Roles != nil {
		entries = append(entries, roleEntries(cfg, *run.Roles, "")...)
	}
	return entries
}

// roleEntries renders one lineup as worker and reviewer slots.
func roleEntries(cfg config.Config, lineup orchestrate.Roles, team string) []Role {
	entries := make([]Role, 0, 1+len(lineup.Reviewers))
	if lineup.Worker.Harness != "" {
		entries = append(entries, Role{
			Role:    "worker",
			Harness: lineup.Worker.Harness,
			Model:   modelName(cfg, lineup.Worker),
			Team:    team,
		})
	}
	return append(entries, reviewerEntries(cfg, lineup.Reviewers, team)...)
}

// reviewerEntries renders reviewers as slots without a worker.
func reviewerEntries(cfg config.Config, reviewers []orchestrate.Role, team string) []Role {
	entries := make([]Role, 0, len(reviewers))
	for i, reviewer := range reviewers {
		if reviewer.Harness == "" {
			continue
		}
		entries = append(entries, Role{
			Role:    fmt.Sprintf("reviewer-%d", i+1),
			Harness: reviewer.Harness,
			Model:   modelName(cfg, reviewer),
			Team:    team,
		})
	}
	return entries
}

// modelName resolves a role's exact model or its harness tier.
func modelName(cfg config.Config, role orchestrate.Role) string {
	return role.ModelFor(cfg.Harness[role.Harness].Tiers)
}

// elapsedSeconds is the run time between its first and last save.
func elapsedSeconds(run *orchestrate.Run) int64 {
	started, err := time.Parse(time.RFC3339, run.Started)
	if err != nil {
		return 0
	}
	updated, err := time.Parse(time.RFC3339, run.Updated)
	if err != nil {
		return 0
	}
	elapsed := updated.Sub(started)
	if elapsed < 0 {
		return 0
	}
	return int64(elapsed / time.Second)
}

// setError keeps the first problem found for a change.
func setError(entry *Change, err error) {
	if entry.Error == "" {
		entry.Error = err.Error()
	}
}
