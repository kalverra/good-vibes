// Package feed builds the machine-readable view of a project's changes and
// runs that the Herdr panel draws. It reads the change store, the run store,
// and the run files through watch.Load; it never changes a run.
package feed

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/kalverra/good-vibes/internal/change"
	"github.com/kalverra/good-vibes/internal/config"
	"github.com/kalverra/good-vibes/internal/markdown"
	"github.com/kalverra/good-vibes/internal/orchestrate"
	"github.com/kalverra/good-vibes/internal/watch"
)

// Version is the feed schema version. It bumps on any breaking change, and the
// panel refuses a version it does not know.
const Version = 1

// Document is one reading of a project.
type Document struct {
	Version int      `json:"version"`
	Project string   `json:"project"`
	Changes []Change `json:"changes"`
}

// Change is one active change, its files, and its newest run.
type Change struct {
	Slug       string  `json:"slug"`
	Title      string  `json:"title"`
	Status     string  `json:"status"`
	Accepted   bool    `json:"accepted"`
	TasksDone  int     `json:"tasks_done"`
	TasksTotal int     `json:"tasks_total"`
	Phases     []Phase `json:"phases"`
	Files      Files   `json:"files"`
	Run        *Run    `json:"run"`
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
	// Usage is the phase's active time, spend, and tokens. It is null when the
	// phase has no checkpointed or in-flight work.
	Usage *Usage `json:"usage,omitempty"`
	// Roles is the phase's lineup with that phase's usage attached.
	Roles []Role `json:"roles"`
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
	ID         string `json:"id"`
	Status     string `json:"status"`
	StopReason string `json:"stop_reason"`
	// Pending is the role whose turn was blocked, if any.
	Pending        string  `json:"pending"`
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
	Started        string  `json:"started"`
	Updated        string  `json:"updated"`
	ElapsedSeconds int64   `json:"elapsed_seconds"`
	// CostUSD is null when no harness reported spend.
	CostUSD  *float64 `json:"cost_usd"`
	Worktree string   `json:"worktree"`
	Branch   string   `json:"branch"`
	// Usage is the run's active time, spend, and tokens across landed
	// checkpoints, unlanded lane checkpoints, and open in-flight windows.
	Usage Usage `json:"usage"`
	// Terminal is the Herdr desktop app terminal the run last reported from,
	// or null outside the app.
	Terminal *string `json:"terminal"`
	// Resume is the exact command that continues the run.
	Resume string `json:"resume"`
	// Roles is one entry per agent slot. Role is always the base role; Team is
	// the lane's phase marker (p3) in a parallel group and empty otherwise.
	Roles []Role `json:"roles"`
	// Lanes is one entry per phase in a parallel group, in design order. It is
	// empty when the run is not in a group.
	Lanes []Lane `json:"lanes"`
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
	Worktree       string `json:"worktree"`
	Landed         bool   `json:"landed"`
	// Usage is the lane's active time, spend, and tokens. It is null when the
	// lane has no checkpointed or in-flight work.
	Usage *Usage `json:"usage,omitempty"`
	// Review is the newest review or handoff verdict for this lane's phase.
	Review *Review `json:"review,omitempty"`
	// Roles is the lane's lineup with that phase's usage attached.
	Roles []Role `json:"roles"`
}

// Usage is active time, spend, and token use for a run, phase, lane, or role.
type Usage struct {
	DurationSeconds int64   `json:"duration_seconds"`
	CostUSD         float64 `json:"cost_usd"`
	HasCost         bool    `json:"has_cost"`
	InputTokens     int     `json:"input_tokens"`
	OutputTokens    int     `json:"output_tokens"`
	CacheReadTokens int     `json:"cache_read_tokens"`
}

// Review is the newest reviewer verdict in the run folder.
type Review struct {
	Reviewer string `json:"reviewer"`
	Verdict  string `json:"verdict"`
	Blockers int    `json:"blockers"`
	Nits     int    `json:"nits"`
	File     string `json:"file"`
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
}

// Build reads every active change, or just one when slug is set. A change that
// cannot be read carries its error and does not fail the document.
func Build(cfg config.Config, projectDir, slug string) (*Document, error) {
	project, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, fmt.Errorf("resolve project: %w", err)
	}
	store := change.NewStore(cfg.ChangesDir(project))
	decisionsDir, _ := cfg.DecisionsDir(project)
	dependencies := change.NewDependencies(store, decisionsDir)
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

// buildChange reads one change and its newest run.
func buildChange(cfg config.Config, project string, dependencies change.Dependencies, ch *change.Change) Change {
	entry := Change{
		Slug:      ch.Slug,
		Phases:    []Phase{},
		DependsOn: []Dependency{},
		Files: Files{
			Proposal: ch.ProposalPath(),
			Design:   ch.DesignPath(),
		},
	}

	run, err := latestRun(project, ch.Slug)
	if err != nil {
		setError(&entry, err)
	}

	display := ch
	if run != nil {
		display = displayChange(cfg, ch, run)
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

	todo, err := loadTodo(display)
	if err != nil {
		setError(&entry, err)
	}
	entry.TasksDone, entry.TasksTotal, entry.Phases = countTodo(todo, run)

	if handoff, err := display.LatestHandoff(); err != nil {
		setError(&entry, err)
	} else if handoff != nil {
		path := handoff.Path
		entry.Files.Handoff = &path
	}

	if run != nil {
		entry.Run, entry.Phases, err = buildRun(cfg, project, ch.Slug, run, entry.Phases)
		if err != nil {
			setError(&entry, err)
		}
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

// latestRun returns the newest run for a change, or nil when it has none.
func latestRun(project, slug string) (*orchestrate.Run, error) {
	run, err := orchestrate.NewStore(project).Latest(slug)
	if err != nil {
		if errors.Is(err, orchestrate.ErrNoRun) {
			return nil, nil
		}
		return nil, err
	}
	return run, nil
}

// displayChange returns the copy of a change a reader should show: the run
// worktree while the run is unfinished, and a finished run's worktree only when
// it holds more progress than the main checkout.
func displayChange(cfg config.Config, main *change.Change, run *orchestrate.Run) *change.Change {
	if run.Worktree == "" {
		return main
	}
	inRun, err := change.NewStore(cfg.ChangesDir(run.Worktree)).Get(main.Slug)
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

// loadTodo parses a change's design TODO. A missing design is not an error.
func loadTodo(ch *change.Change) (*change.Todo, error) {
	design, err := ch.LoadDesign()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	todo, err := design.Todo()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ch.DesignPath(), err)
	}
	return todo, nil
}

// countTodo returns the project-wide and per-phase task counts. A parallel
// group's unlanded lanes add the tasks they have already approved, matching
// the text status command.
func countTodo(todo *change.Todo, run *orchestrate.Run) (int, int, []Phase) {
	phases := make([]Phase, 0)
	if todo == nil {
		return 0, 0, phases
	}
	total := 0
	for _, phase := range todo.Phases {
		total += len(phase.Tasks)
	}
	extra := laneTicks(run, todo)
	done := 0
	for _, phase := range todo.Phases {
		phaseDone := extra[phase.Number]
		for _, task := range phase.Tasks {
			if task.Done {
				phaseDone++
			}
		}
		done += phaseDone
		phases = append(phases, Phase{
			Number:     phase.Number,
			Name:       phase.Name,
			TasksDone:  phaseDone,
			TasksTotal: len(phase.Tasks),
			Roles:      []Role{},
		})
	}
	return done, total, phases
}

// laneTicks counts the unlanded lanes' approved tasks per phase, skipping a
// task the run worktree already ticks.
func laneTicks(run *orchestrate.Run, todo *change.Todo) map[int]int {
	ticks := make(map[int]int)
	if run == nil || run.Group == nil {
		return ticks
	}
	ticked := doneTaskSet(todo)
	for task, checkpoint := range run.LaneApproved() {
		if task <= 0 || checkpoint.Phase <= 0 || ticked[task] {
			continue
		}
		ticks[checkpoint.Phase]++
	}
	return ticks
}

// doneTaskSet maps a design's 1-based global task numbers to whether they are
// already ticked.
func doneTaskSet(todo *change.Todo) map[int]bool {
	done := make(map[int]bool)
	if todo == nil {
		return done
	}
	global := 0
	for _, phase := range todo.Phases {
		for _, task := range phase.Tasks {
			global++
			if task.Done {
				done[global] = true
			}
		}
	}
	return done
}

// moreDoneTasks reports whether the worktree copy has more ticked tasks than
// the main checkout copy.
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

// buildRun reads the run's files through watch.Load and fills the fields the
// run record owns. It also returns the design phases with their telemetry, so a
// single rollup pass covers run, phase, lane, and role usage.
func buildRun(
	cfg config.Config,
	project, slug string,
	run *orchestrate.Run,
	phases []Phase,
) (*Run, []Phase, error) {
	snapshot, err := watch.Load(cfg, project, slug, run.ID, 0)
	if err != nil {
		return nil, phases, err
	}
	total := runUsage(run)
	for i := range phases {
		phase := &phases[i]
		rollup := phaseUsage(run, phase.Number)
		phase.Usage = rollup.pointer()
		phase.Roles = withRoleUsage(phaseRoleEntries(cfg, run, phase.Number), rollup.roles)
	}
	entry := &Run{
		ID:             run.ID,
		Status:         string(run.Status),
		StopReason:     snapshot.StopReason,
		Pending:        pendingRole(run, snapshot),
		Phase:          snapshot.Phase,
		PhaseName:      snapshot.PhaseName,
		Task:           snapshot.Task,
		TaskText:       snapshot.TaskText,
		Round:          snapshot.Round,
		MaxRounds:      snapshot.MaxRounds,
		Attempt:        snapshot.Attempt,
		VerifyFails:    snapshot.VerifyFails,
		MaxVerifyFails: snapshot.MaxVerifyFails,
		Verify:         snapshot.Verify,
		Started:        run.Started,
		Updated:        run.Updated,
		ElapsedSeconds: elapsedSeconds(run),
		CostUSD:        runCost(run),
		Worktree:       run.Worktree,
		Branch:         run.Branch,
		Usage:          total.value(),
		Resume:         fmt.Sprintf("good-vibes implement %s --run %s", slug, run.ID),
		Roles:          withRoleUsage(roles(cfg, run), total.roles),
		Lanes:          buildLanes(cfg, run, snapshot, phases),
	}
	if run.Terminal != "" {
		terminal := run.Terminal
		entry.Terminal = &terminal
	}
	entry.Review = reviewFromWatch(snapshot.Review)
	return entry, phases, nil
}

// buildLanes joins a parallel group's saved lanes with the run snapshot, the
// design's per-phase counts, and each lane's usage and review. It returns an
// empty slice outside a group.
func buildLanes(
	cfg config.Config,
	run *orchestrate.Run,
	snapshot *watch.Snapshot,
	phases []Phase,
) []Lane {
	lanes := make([]Lane, 0)
	if run.Group == nil {
		return lanes
	}
	watched := make(map[int]watch.Lane, len(snapshot.Lanes))
	for _, lane := range snapshot.Lanes {
		watched[lane.Phase] = lane
	}
	progress := make(map[int]Phase, len(phases))
	for _, phase := range phases {
		progress[phase.Number] = phase
	}
	for i, saved := range run.Group.Lanes {
		rollup := laneUsage(saved)
		lane := Lane{
			Number:         i + 1,
			Team:           fmt.Sprintf("p%d", saved.Phase),
			Phase:          saved.Phase,
			Task:           saved.Task,
			TaskText:       saved.TaskText,
			Round:          saved.Round,
			Attempt:        saved.Attempt,
			VerifyFails:    saved.VerifyFails,
			MaxVerifyFails: max(1, cfg.Implement.Verify.MaxFails),
			Status:         saved.Status,
			Verify:         saved.Verify,
			Pending:        saved.Pending,
			Landed:         i < run.Group.Landed,
			Usage:          rollup.pointer(),
			Roles:          withRoleUsage(phaseRoleEntries(cfg, run, saved.Phase), rollup.roles),
		}
		if seen, ok := watched[saved.Phase]; ok {
			lane.PhaseName = seen.PhaseName
			lane.MaxRounds = seen.MaxRounds
			lane.MaxVerifyFails = seen.MaxVerifyFails
			lane.TasksTotal = seen.TasksTotal
			if seen.TaskText != "" {
				lane.TaskText = seen.TaskText
			}
			lane.Review = reviewFromWatch(seen.Review)
		}
		if phase, ok := progress[saved.Phase]; ok {
			lane.PhaseName = phase.Name
			lane.TasksDone = phase.TasksDone
			lane.TasksTotal = phase.TasksTotal
		}
		// Landing removes the lane worktree, so a landed lane has none to show.
		if !lane.Landed {
			lane.Worktree = saved.Worktree
		}
		lanes = append(lanes, lane)
	}
	return lanes
}

// scopeUsage sums checkpoints and in-flight windows for one scope. It keeps
// milliseconds until the end so many short turns do not lose time to per-item
// truncation.
type scopeUsage struct {
	durationMS int64
	usage      Usage
	roles      map[string]orchestrate.Usage
}

// addCheckpoint adds one completed task or phase checkpoint.
func (s *scopeUsage) addCheckpoint(checkpoint orchestrate.Checkpoint) {
	s.addWindow(
		checkpoint.Usage.DurationMS,
		checkpoint.Usage.CostUSD,
		checkpoint.Usage.HasCost,
		checkpoint.Usage.InputTokens,
		checkpoint.Usage.OutputTokens,
		checkpoint.Usage.CacheReadTokens,
	)
	for name, role := range checkpoint.Usage.Roles {
		s.addRole(name, role)
	}
}

// addInFlight adds one open task or handoff window.
func (s *scopeUsage) addInFlight(totals *orchestrate.Usage) {
	if totals == nil {
		return
	}
	s.addWindow(
		totals.DurationMS,
		totals.CostUSD,
		totals.HasCost,
		totals.InputTokens,
		totals.OutputTokens,
		totals.CacheReadTokens,
	)
	for name, role := range totals.Roles {
		s.addRole(name, role)
	}
}

// addWindow adds one usage window's totals.
func (s *scopeUsage) addWindow(ms int64, cost float64, hasCost bool, in, out, cache int) {
	s.durationMS += ms
	if hasCost {
		s.usage.CostUSD += cost
		s.usage.HasCost = true
	}
	s.usage.InputTokens += in
	s.usage.OutputTokens += out
	s.usage.CacheReadTokens += cache
}

// addRole adds one role's share of a window.
func (s *scopeUsage) addRole(name string, role orchestrate.Usage) {
	if name == "" {
		return
	}
	if s.roles == nil {
		s.roles = make(map[string]orchestrate.Usage)
	}
	current := s.roles[name]
	current.DurationMS += role.DurationMS
	current.CostUSD += role.CostUSD
	current.HasCost = current.HasCost || role.HasCost
	current.InputTokens += role.InputTokens
	current.OutputTokens += role.OutputTokens
	current.CacheReadTokens += role.CacheReadTokens
	s.roles[name] = current
}

// value returns the accumulated usage with milliseconds converted to seconds.
func (s *scopeUsage) value() Usage {
	usage := s.usage
	usage.DurationSeconds = s.durationMS / 1000
	return usage
}

// pointer returns the accumulated usage, or nil when every field is zero.
func (s *scopeUsage) pointer() *Usage {
	usage := s.value()
	if usage.empty() {
		return nil
	}
	return &usage
}

// empty reports whether a usage block has nothing to show.
func (u Usage) empty() bool {
	return u.DurationSeconds == 0 &&
		u.CostUSD == 0 &&
		!u.HasCost &&
		u.InputTokens == 0 &&
		u.OutputTokens == 0 &&
		u.CacheReadTokens == 0
}

// runUsage sums landed checkpoints, unlanded lane checkpoints, and every open
// in-flight window. A landed lane is already folded into run.Checkpoints, so
// its source checkpoints are skipped to avoid counting them twice.
func runUsage(run *orchestrate.Run) scopeUsage {
	var total scopeUsage
	for _, checkpoint := range run.Checkpoints {
		total.addCheckpoint(checkpoint)
	}
	if run.Group == nil {
		total.addInFlight(run.InFlight)
		return total
	}
	for i := run.Group.Landed; i < len(run.Group.Lanes); i++ {
		lane := run.Group.Lanes[i]
		for _, checkpoint := range lane.Checkpoints {
			total.addCheckpoint(checkpoint)
		}
	}
	for _, lane := range run.Group.Lanes {
		total.addInFlight(lane.InFlight)
	}
	return total
}

// phaseUsage sums the checkpoints and in-flight window that belong to one
// phase.
func phaseUsage(run *orchestrate.Run, phase int) scopeUsage {
	var total scopeUsage
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Phase == phase {
			total.addCheckpoint(checkpoint)
		}
	}
	if run.Group == nil {
		if run.Phase == phase {
			total.addInFlight(run.InFlight)
		}
		return total
	}
	for i := run.Group.Landed; i < len(run.Group.Lanes); i++ {
		lane := run.Group.Lanes[i]
		for _, checkpoint := range lane.Checkpoints {
			if checkpoint.Phase == phase {
				total.addCheckpoint(checkpoint)
			}
		}
		if lane.Phase == phase {
			total.addInFlight(lane.InFlight)
		}
	}
	return total
}

// laneUsage sums one lane's own checkpoints and its open window.
func laneUsage(saved orchestrate.LaneState) scopeUsage {
	var total scopeUsage
	for _, checkpoint := range saved.Checkpoints {
		total.addCheckpoint(checkpoint)
	}
	total.addInFlight(saved.InFlight)
	return total
}

// withRoleUsage attaches the matching usage block to each lineup entry.
func withRoleUsage(entries []Role, usage map[string]orchestrate.Usage) []Role {
	out := make([]Role, 0, len(entries))
	for _, entry := range entries {
		if role, ok := usage[entry.Role]; ok {
			entry.Usage = roleUsagePointer(role)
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

// roleUsagePointer converts a saved role total to a feed usage block.
func roleUsagePointer(role orchestrate.Usage) *Usage {
	usage := Usage{
		DurationSeconds: role.DurationMS / 1000,
		CostUSD:         role.CostUSD,
		HasCost:         role.HasCost,
		InputTokens:     role.InputTokens,
		OutputTokens:    role.OutputTokens,
		CacheReadTokens: role.CacheReadTokens,
	}
	if usage.empty() {
		return nil
	}
	return &usage
}

// reviewFromWatch converts a watched verdict to a feed verdict.
func reviewFromWatch(review *watch.Review) *Review {
	if review == nil {
		return nil
	}
	return &Review{
		Reviewer: review.Reviewer,
		Verdict:  review.Verdict,
		Blockers: review.Blockers,
		Nits:     review.Nits,
		File:     review.Path,
	}
}

// pendingRole returns the blocked role. A parallel group saves pending on the
// lane, so the first pending lane stands in for the run, qualified with its
// phase so it identifies both the role and the lane.
func pendingRole(run *orchestrate.Run, snapshot *watch.Snapshot) string {
	if snapshot.Pending != "" {
		return snapshot.Pending
	}
	if run.Group == nil {
		return ""
	}
	for _, lane := range run.Group.Lanes {
		if lane.Pending == "" {
			continue
		}
		suffix := fmt.Sprintf("-p%d", lane.Phase)
		if strings.HasSuffix(lane.Pending, suffix) {
			return lane.Pending
		}
		return lane.Pending + suffix
	}
	return ""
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
	for i, reviewer := range lineup.Reviewers {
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

// runCost adds every approved task's spend. A landed lane's cost is already in
// the run's checkpoints, so only unlanded lanes are added.
func runCost(run *orchestrate.Run) *float64 {
	var total float64
	reported := false
	for _, checkpoint := range run.Checkpoints {
		if checkpoint.Usage.HasCost {
			total += checkpoint.Usage.CostUSD
			reported = true
		}
	}
	if run.Group != nil {
		for i := run.Group.Landed; i < len(run.Group.Lanes); i++ {
			for _, checkpoint := range run.Group.Lanes[i].Checkpoints {
				if checkpoint.Usage.HasCost {
					total += checkpoint.Usage.CostUSD
					reported = true
				}
			}
		}
	}
	if !reported {
		return nil
	}
	return &total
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
