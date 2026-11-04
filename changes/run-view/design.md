# Design: Build one run view for status, watch, and the panel

## Context

This change builds on `usage-rollup`, which adds `orchestrate.Usage`, `Run.Usage(scope)`, and `LaneState.Usage()`.

Four readers work out run progress from files today:

- **Feed** (`internal/feed/feed.go`, behind `status --json` and the Herdr panel). `buildChange` picks a copy with
  `displayChange`, counts tasks with `countTodo` and `laneTicks`, then `buildRun` calls `watch.Load`. That loads the run
  a second time, parses the design again, and reads a log tail the feed drops. `pendingRole` qualifies a lane's blocked
  role, and `buildLanes` joins saved lanes with the snapshot.
- **Watch** (`internal/watch/watch.go`, `render.go`, called from `internal/cli/watch.go`). `Load` builds a `Snapshot`.
  `loadPosition` always prefers the run worktree, even for a finished run, and uses `todo.Counts()` without lane ticks.
  `loadReview` and `loadLaneReview` parse verdict files.
- **`status` text** (`internal/cli/change_cmds.go`). `printStatusTable` and `printStatus` call `changeForRun`
  (`internal/cli/implement.go`) and add `laneTicks` from their own copy of `doneTaskSet`.
- **Implement preview** (`chooseResume` in `internal/cli/implement.go`). It reads the brief from the worktree's changes
  folder when it exists, else the main tree.

**Copies.** `doneTaskSet`, `moreDoneTasks`, and `doneTasks` exist in both `feed.go` and `internal/cli`. `laneTicks`
exists in both, with different return types.

**Copy rules.** `displayChange` and `changeForRun` agree in effect. Use the worktree copy for a running or stopped run,
and for a done run only when the worktree has more ticked tasks. `loadPosition` breaks that rule for done runs.

**Phase state.** Only `phaseState` in `internal/herdr/mod/panel.js` decides done, active, or queued. The panel then
groups contiguous phases and sums their usage in `groupUsage`. `usage-rollup` left `groupUsage` for this change.

**Import graph.** `feed` imports `watch` and `orchestrate`. `watch` imports `orchestrate` and `change`, and must not
import `tui` (`docs/decisions/run-watch.md`). `cli` imports all of them. `orchestrate` imports none of them.

**Constraints.** `herdr-panel-consolidate`: the feed aggregates, and the panel renders `status --json`.
`parallel-phases`: lanes tick their own worktree designs, and `Run.LaneApproved` lists unlanded lanes' approved tasks.
The panel mod keeps its 8 files.

## Approach

### Package `internal/runview`

A new package owns the read side of a run. It imports `orchestrate`, `change`, and `config`. `feed`, `watch`, and `cli`
import it. `orchestrate` does not, so there is no cycle. `tui-run-view` will import it from `tui`.

It does not live in `orchestrate`. The view reads both change copies and the review files, and it serves readers in
other processes. Keeping it out of the orchestrator keeps the run loop's package about running.

```go
// Load reads one change and its run once. An empty runID uses the newest run.
// A change that never ran returns a view with Run nil. It fails only when the
// run cannot be read or neither the change nor the run exists.
func Load(cfg config.Config, project, slug, runID string) (*View, error)

// ChangeCopy is the copy of a change a reader shows for a run: the worktree
// copy while the run is running or stopped, and for a done run only when the
// worktree copy has more ticked tasks. Otherwise the main copy.
func ChangeCopy(cfg config.Config, main *change.Change, run *orchestrate.Run) *change.Change

type View struct {
	Slug       string
	Run        *orchestrate.Run // nil when the change never ran
	Change     *change.Change   // the copy to show; nil when no copy can be read
	InRun      bool             // Change is the worktree copy
	TasksDone  int              // includes unlanded lanes' approved tasks
	TasksTotal int
	Phases     []Phase          // design order, plus any lane phase the design lacks
	Lanes      []Lane           // the current group in design order; empty outside one
	Position   Position         // the run cursor with names from the design
	Pending    string           // blocked role, qualified with -p<n> for a lane
	Review     *Review          // newest verdict in the run folder
	Usage      orchestrate.Usage // Run.Usage(RunScope())
	InFlight   orchestrate.Usage // the run cursor's open window
	Problem    string           // first non-fatal read problem
}

type Phase struct {
	Number, TasksDone, TasksTotal int
	Name  string
	State PhaseState
	Tasks []Task
	Usage orchestrate.Usage // Run.Usage(PhaseScope(n))
	Lane  *Lane             // set when the phase is a lane in the current group
}

type Task struct {
	Number int               // 1-based across the change
	Text   string
	Done   bool              // ticked in the copy, or approved in an unlanded lane
	Usage  orchestrate.Usage // Run.Usage(TaskScope(n))
}

type Lane struct {
	Number, Phase, Task, Round, MaxRounds, TasksDone, TasksTotal int
	Attempt, VerifyFails, MaxVerifyFails                        int
	PhaseName, TaskText, Status, Verify, Pending, Worktree      string
	Landed          bool
	Review          *Review
	Usage, InFlight orchestrate.Usage // LaneScope(i) and the lane's open window
}

type PhaseState string // "done", "active", "queued"

type Segment struct {
	State                              PhaseState
	First, Last                        int
	TasksDone, TasksTotal, Unlanded    int
	Usage                              orchestrate.Usage
}

func (v *View) Segments() []Segment
func (v *View) Next() (Phase, Task, bool)
```

`Position` holds `Phase`, `PhaseName`, `Task`, `TaskText`, `Round`, `MaxRounds`, and `MaxVerifyFails`. `Review` keeps
the fields of today's `watch.Review`: `File`, `Path`, `Reviewer`, `Verdict`, `Approved`, `Blockers`, `Nits`, and
`Broken`.

### Rules the view owns

- **Run.** `Load` uses `Store.Load(runID)` or `Store.Latest(slug)`. It rejects a run that belongs to another slug. That
  check moves from `watch.Load`.
- **Copy.** `ChangeCopy` is the only copy rule. Watch now follows it, so a done and merged run reads the main copy.
- **Progress.** `Task.Done` is true when the copy ticks the task or `Run.LaneApproved` holds its global number. Phase
  and change counts sum `Task.Done`. This is the one `laneTicks`. The global numbering helper replaces both
  `doneTaskSet` copies.
- **Phase state.** This is a port of `panel.js` `phaseState`:
  1. When the phase is a lane in the current group: a `done` lane, or all tasks done, gives `done`. A `pending` lane
     with no tasks done gives `queued`. Anything else gives `active`.
  2. When the run is running or stopped and its cursor is on this phase: `active`.
  3. All tasks done: `done`. Some done: `active`. None done: `queued`.

  "Blocked" stays in the panel, because it depends on live Herdr terminals. The Go side sends `Lane.Pending` and
  `Lane.Status`.
- **Segments.** Walk phases in order. Group each run of contiguous `done` phases into one segment, and each run of
  contiguous `queued` phases into one segment. Each `active` phase is its own segment. `Unlanded` counts done phases
  whose lane has not landed. Segment usage is `Usage.Add` over its phases' rollup values. The landed-lane and in-flight
  rules stay inside each `PhaseScope`.
- **Lanes and reviews.** `Lane` joins `Group.Lanes[i]` with the design phase. A landed lane has an empty `Worktree`. The
  verdict parsing (`newest`, `parseReview`, the `review-p<n>-` and `handoff-p<n>-` prefixes) moves from `watch` into
  `runview/review.go`.
- **Spend.** All numbers come from `Run.Usage`. The view never sums checkpoints.
- **Pending.** This is the feed's `pendingRole`. It uses the run cursor's role first, then the first pending lane,
  qualified with `-p<n>`.

### Readers

- **`status` text.** `printStatusTable` and `printStatus` load a view per change. They print `TasksDone/TasksTotal`,
  lanes from `View.Lanes`, and `next:` from `View.Next()`. `changeForRun`, both `laneTicks`, `doneTaskSet`,
  `moreDoneTasks`, and `doneTasks` leave `internal/cli`.
- **Implement preview.** `chooseResume` reads the brief from `change.NewStore(filepath.Dir(copy.Dir))`, where `copy` is
  the result of `runview.ChangeCopy`.
- **Feed.** `buildChange` calls `runview.Load` once and maps the view to the wire shape. `displayChange`, `countTodo`,
  `laneTicks`, `doneTaskSet`, `moreDoneTasks`, `doneTasks`, `pendingRole`, `reviewFromWatch`, and the `watch` import go
  away. Role lineups (`roles`, `phaseRoleEntries`, `roleEntries`) stay in the feed, because model names are a wire
  detail. The wire changes:
  - `Phase.State` (`"state"`): `"done"`, `"active"`, or `"queued"`.
  - `Change.Segments` (`"segments"`): `state`, `first`, `last`, `tasks_done`, `tasks_total`, `unlanded`, and `usage`.
  - Phases include lane-only phases, so the panel no longer merges lanes into phases.
  - `feed.Version` and `FEED_VERSION` go to 3.
- **Panel.** `phaseStream` walks `change.segments`. A done or queued segment renders a summary row, or its phases'
  compact rows when expanded. An active segment renders its phase card. `phaseState`, `groupUsage`, the grouping loop,
  and the lane-only branch of `phaseEntries` go away. The panel still finds a phase's lane by number for its card.
- **Watch.** `watch.Load`, `Snapshot`, `Lane`, `Review`, `loadPosition`, `laneSnapshots`, `fillLanePhases`, and the
  review loaders go away. The package keeps the log tail and the frame:

  ```go
  type Tail struct{ Name string; Lines []string }
  func LoadTail(runDir string, lines int) Tail
  func Render(v *runview.View, tail Tail, width int, color bool) string
  ```

  `cli/watch.go` calls `runview.Load` and `watch.LoadTail` on each refresh. The frame does not change, except that the
  task count now includes lane ticks. `watch` still has no `tui` dependency.

### Rejected options

- **The feed as the shared source, with watch parsing JSON.** The feed is a wire format for the panel. Go readers would
  pay for a JSON round trip and be limited to its fields.
- **The view in `internal/orchestrate`.** That works for imports, but it puts a cross-copy file reader into the run
  loop's package. No reader needs it there. `tui-run-view` still gets the view through `runview`.
- **Keep `watch.Load` as a thin wrapper.** It would become a pass-through over `runview.Load` with a renamed type.
  Deleting it leaves one loader.
- **Keep phase state in the panel and send only counts.** That keeps the one rule no Go code can test or reuse.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes check`, `good-vibes docs lint`, and `herdr-app check` (when
  installed) pass.
- **`runview` table tests** with fixture projects under `internal/runview/testdata/`:
  - **Copy rule:** running and stopped runs read the worktree. A done run reads the worktree only when it has more
    ticks. A missing worktree folder reads main. A run with no worktree reads main.
  - **Lane ticks:** in a group with one landed and one unlanded lane, the unlanded lane's approved tasks count once. A
    task both ticked in the copy and approved in a lane counts once.
  - **Phase state:** each branch of the rule, including a lane-only phase, a `pending` lane with no ticks, a sequential
    stopped run on its cursor phase, and a done lane with unticked design tasks.
  - **Segments:** for phases 1–13 done (12–13 unlanded lanes), 14 active, 15 done, 16–17 active, and 18–35 queued, the
    segments are `done 1–13 (unlanded 2)`, `active 14`, `done 15`, `active 16`, `active 17`, and `queued 18–35`. Segment
    usage equals `Usage.Add` of its phases.
  - **Reviews:** a lane's review picks its own phase's newest file. An unreadable verdict marks `Broken`.
  - **Wrong slug:** a run id from another change is an error.
- **Agreement during a parallel group:** for one fixture run, `watch --once`, `status <slug>`, `status`, and
  `status --json` report the same `done/total` and the same per-phase states. One CLI test in `internal/cli` asserts
  this against the shared fixture.
- **Feed golden:** `internal/feed/testdata/document.golden.json` gains `state` and `segments` and has version 3.
- **Panel:** by hand in Herdr against a live parallel run. Folded ranges, unlanded notes, and active cards match the
  segments in `status --json`.

## Risks

- **Watch on a done, merged run now reads main.** Before, it read a stale worktree copy. Counts may differ from what
  people saw before. This is the fix the proposal asks for.
- **Load cost per panel refresh.** `status --json` now reads each run once instead of twice. A project with many changes
  still parses two designs per change with a run. That is no worse than today.
- **Panel and feed version skew.** An installed mod at an older version shows the version error until
  `good-vibes herdr setup` runs.
- **Ported rule drift.** If the JS rule had cases the port misses, the panel's folding changes. The segment table test
  uses the 35-phase scenario from `herdr-panel-consolidate`, and the manual check compares against a live run.
- **Lane-only phases.** A lane whose phase is missing from the copy's design gets a phase with no tasks and the lane's
  saved name. A design edited mid-run could show it until the lane lands.

## TODO

### Phase 1: Run view behind status and the implement preview

- [x] Add `internal/runview` with `Load`, `ChangeCopy`, `View`, `Phase`, `Task`, `Lane`, `Position`, `Review`,
      `Segments`, and `Next`. Port the copy rule, lane-tick progress, the `panel.js` phase-state rule, segments, pending
      role, lane rows, and review parsing, with spend from `Run.Usage`. Add the table tests and fixtures from
      Verification under `internal/runview/`.
- [x] Make `printStatusTable`, `printStatus`, and `writeGroupLanes` in `internal/cli/change_cmds.go` read the view, and
      make `chooseResume` read the brief from `runview.ChangeCopy`. Delete `changeForRun`, `laneTicks`, `doneTaskSet`,
      `moreDoneTasks`, and `doneTasks` from `internal/cli`. Update the status tests, and update the copy-rule paragraph
      in "Worktree and main tree" in `docs/concepts/orchestrated-runs.md`.

### Phase 2: Feed and panel render the view

- [x] Rebuild `buildChange` and `buildRun` in `internal/feed/feed.go` on one `runview.Load` per change. Add
      `Phase.State` and `Change.Segments`, include lane-only phases, set `feed.Version` and `FEED_VERSION` to 3, and
      drop the `watch` import and the copied helpers. Regenerate `internal/feed/testdata/document.golden.json`.
- [x] Make `phaseStream` in `internal/herdr/mod/panel.js` walk `change.segments` and read `phase.state`. Delete
      `phaseState`, `groupUsage`, the grouping loop, and the lane-only branch of `phaseEntries`.
- [x] Docs: update the `status --json` section of `docs/reference/commands.md` (`state`, `segments`, version 3) and the
      phase stream paragraphs in `docs/guides/herdr.md` to say the binary decides phase state and folding. Add
      `internal/runview/*.go` to the `sources` of `docs/concepts/orchestrated-runs.md`, and run `good-vibes docs lint`.

### Phase 3: Watch renders the view

- [x] Replace `watch.Load` and `Snapshot` with `watch.LoadTail` and `Render(view, tail, width, color)`. Make
      `internal/cli/watch.go` load a `runview.View` per refresh, and delete the position, lane, and review loaders from
      `internal/watch`. Update `internal/watch/render_test.go` to render from view fixtures, and add the agreement test
      that `watch --once`, `status`, and `status --json` show the same done counts during a parallel group.
- [x] Docs: update the `watch` paragraph in `docs/reference/commands.md` and "Stopping and observing" in
      `docs/concepts/orchestrated-runs.md` (watch follows the shared copy rule and counts lane ticks), and run
      `good-vibes docs lint`.
