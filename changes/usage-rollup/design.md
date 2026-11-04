# Design: Use one usage value and one rollup for run spend

## Context

Spend lives in `internal/orchestrate` and is read by `internal/feed`, `internal/tui`, and the Herdr panel
(`internal/herdr/mod/panel.js`).

**Shapes today.**

- `harness.Usage` (`internal/harness/activity.go`) is one turn's delta: tokens, `CostUSD`, `HasCost`. It stays as is. It
  is the input, not a total.
- `taskUsageTotals` (`internal/orchestrate/task_totals.go`) is the lane's private task and handoff accumulator. It uses
  a `time.Duration` and lower-case fields, plus a `roles` map only when it folds a lane.
- `UsageTotals` and `RoleUsage` (`internal/orchestrate/state.go`) carry `Cursor.InFlight` and role splits. `RoleUsage`
  exists only to stop `Roles` from nesting.
- `Checkpoint` copies the same six fields inline (`DurationMS`, `CostUSD`, `HasCost`, three token counts) plus `Roles`.
- `feed.Usage` and `feed.scopeUsage` (`internal/feed/feed.go`) rebuild the sum for the wire.
- The TUI keeps `taskStat` (`cost`, `hasCost`, `duration`) and `agentCard` (`tokensIn`, `tokensOut`, `cost`, `hasCost`)
  in `internal/tui/dashboard.go`, and `orchestrate.PlanTask` carries `Duration`, `CostUSD`, `HasCost`.

**Summing loops today.** `laneTotals` (`group.go`), `addTotals` (`integrate.go`), `mergeRoles`,
`UsageTotals.addRoleUsage`, and `taskUsageTotals.add` (`task_totals.go`), `writeSummaryTotals` and `summaryPhaseTotals`
(`summary.go`), `runUsage`, `phaseUsage`, `laneUsage`, and `runCost` (`feed.go`), `runCost` and `phaseTotals`
(`internal/tui/dashboard_render.go`), and `groupUsage` (`panel.js`).

**Known disagreements.**

- `laneTotals` adds `checkpoint.CostUSD` even when `HasCost` is false. Every other loop skips unknown cost.
- `feed.Run.CostUSD` comes from `runCost` (checkpoints only). `feed.Run.Usage.CostUSD` comes from `runUsage`
  (checkpoints plus in-flight). They differ during a live turn, and `panel.js` `runCostValue` falls back between them.
- `runUsage` skips the run cursor's `InFlight` whenever a group exists, so an integration turn's live spend is missing.
  It also adds `InFlight` for landed lanes, which landing already folded into the run.
- The summary reads only `run.Checkpoints`. The feed adds unlanded lane checkpoints.
- "Skip `Group.Lanes[:Landed]`" is written out in `Run.LaneApproved` (`state.go`), `runUsage`, `phaseUsage`, and
  `runCost`.
- A task window's checkpoint duration is task wall-clock time (`taskTotals` sets it from `taskStarted`). Its
  `InFlight.DurationMS` is the sum of turn times. The same window reports two different durations before and after it
  checkpoints.
- `planFor` (`plan.go`) keys checkpoints by `Task`. A landed lane's `phase-N` checkpoint carries the phase's last task
  number, so the dashboard shows the whole lane's spend on that one task.

**Constraints.** `state.json` may break; old runs may load with zero usage. `herdr-panel-consolidate` makes the feed the
place that aggregates and the panel a renderer of `status --json`. The panel's mod keeps its 8 files
(`internal/herdr/install_test.go`).

## Approach

### One value: `orchestrate.Usage`

Replace `taskUsageTotals`, `UsageTotals`, and `RoleUsage` with one exported type in a new
`internal/orchestrate/usage.go`:

```go
// Usage is active time, spend, and tokens for any slice of a run. CostUSD
// counts only when HasCost is true. CacheReadTokens is part of InputTokens.
// Roles splits the same numbers by role; a role entry never has its own Roles.
type Usage struct {
	DurationMS      int64            `json:"duration_ms,omitempty"`
	CostUSD         float64          `json:"cost_usd,omitempty"`
	HasCost         bool             `json:"has_cost,omitempty"`
	InputTokens     int              `json:"input_tokens,omitempty"`
	OutputTokens    int              `json:"output_tokens,omitempty"`
	CacheReadTokens int              `json:"cache_read_tokens,omitempty"`
	Roles           map[string]Usage `json:"roles,omitempty"`
}

func (u Usage) Add(o Usage) Usage                         // sums, merges Roles into a new map
func (u *Usage) Record(role string, delta harness.Usage) // one turn delta, total and role
func (u *Usage) RecordTurn(role string, d time.Duration) // a role's turn time
func (u Usage) Empty() bool
```

- `Add` holds the unknown-cost rule: it adds `o.CostUSD` only when `o.HasCost`, and `HasCost` is the OR. It never
  aliases either input's `Roles` map, so callers drop `cloneUsageTotals` and `maps.Clone` on role maps.
- `Record` replaces `UsageTotals.addRoleUsage` and `taskUsageTotals.add`. `RecordTurn` replaces the body of
  `lane.addRoleDuration`.
- `Usage` uses one map type for roles. Go allows a struct to hold a map of itself. `Add` merges a role entry's scalar
  fields only, so nesting cannot grow.

**Serialization.** `Checkpoint` drops its six inline fields and `Roles`, and gains `Usage Usage` with `json:"usage"`.
`Cursor.InFlight` becomes `*Usage` and keeps `json:"in_flight,omitempty"`. Old `state.json` files load, but their
checkpoints show zero usage. That is allowed by the proposal.

**One window per task or handoff.** The lane keeps its open window in `Cursor.InFlight` only. `taskUsage` and
`handoffUsage` go away. `beginTask` and `beginHandoff` set `InFlight = &Usage{}` and note the start time. Each save and
the close set `InFlight.DurationMS` to the window's wall-clock time since start, so the in-flight number and the
checkpoint number mean the same thing. Role entries keep turn time from `RecordTurn`. A checkpoint copies the closed
window into `Checkpoint.Usage`, then clears `InFlight`. This removes `taskTotals`, `handoffTotals`, and `inFlightRoles`.

### One rollup: `Run.Usage(scope)`

Add the rollup in `internal/orchestrate/rollup.go`:

```go
type Scope struct{ /* unexported kind and number */ }

func RunScope() Scope
func PhaseScope(phase int) Scope      // design phase number
func LaneScope(index int) Scope       // 0-based index into Group.Lanes
func TaskScope(global int) Scope      // 1-based task number across the change

func (run *Run) Usage(scope Scope) Usage
func (lane LaneState) Usage() Usage   // its checkpoints plus its InFlight
```

Role spend is not its own scope. A caller reads `Run.Usage(scope).Roles[name]`.

The rollup holds these rules, and no other code repeats them:

1. **Landed lanes.** `Group.Lanes[:Landed]` count for nothing in run, phase, or task scope. Their checkpoints and
   in-flight window are already folded into one `run.Checkpoints` entry. A new `run.unlandedLanes()` helper is the only
   place that slices by `Landed`. `LaneApproved` uses it too.
2. **Unlanded lanes.** Their checkpoints and in-flight windows count in run, phase, and task scope.
3. **In-flight windows.** The run cursor's `InFlight` always counts, also during a group, so integration turns show. It
   belongs to `run.Phase` for phase scope. A lane's `InFlight` belongs to `lane.Phase`.
4. **Unknown cost.** Handled by `Add`.
5. **Lane scope.** `LaneScope(i)` returns `Group.Lanes[i].Usage()` whether or not the lane has landed. The feed shows a
   landed lane's own totals until the group ends.
6. **Task scope.** It counts only task checkpoints, which are named `task-<global>`. The name comes from one
   `taskCheckpointName(global)` helper that `lane.approve` also uses to write it. Phase, review-fix, integration, and
   final checkpoints never count toward a task. In-flight windows never count toward a task either. A live display reads
   a cursor's `InFlight` directly. A landed lane's tasks have no task usage; their phase has it.

### Callers

- **Landing.** `laneTotals` becomes `saved.Usage()`. `addTotals` becomes `Usage.Add`. `saveCheckpoint`,
  `saveIntegrationCheckpoint`, and `saveFinalCheckpoint` take a `Usage`. This fixes the unknown-cost bug.
- **Summary.** `writeSummaryTotals` uses `run.Usage(RunScope())`. `summaryPhaseTotals` uses `run.Usage(PhaseScope(n))`.
  The checkpoint names and counts still come from `run.Checkpoints`. A summary written while lanes are unlanded now
  counts them, the same as the feed.
- **Feed.** `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` go away. One
  `wireUsage(orchestrate.Usage) *Usage` converts to the existing wire block (`duration_seconds` and the rest). It
  returns nil when `Empty`. `Run.Usage` stays a value. `feed.Run.CostUSD` is removed, because it was a second, stale run
  cost. `feed.Version` goes to 2, and `FEED_VERSION` in `internal/herdr/mod/feed.js` goes to 2. The panel's
  `runCostValue` reads `run.usage` only.
- **TUI.** `planFor` fills `PlanTask.Usage` from `run.Usage(TaskScope(n))` and drops `Duration`, `CostUSD`, and
  `HasCost`. This fixes the landed-lane misattribution. `taskStat` and `agentCard` hold an `orchestrate.Usage` that
  event deltas feed through `Record`, in place of their loose fields. `runCost` and `phaseTotals` add values with
  `Usage.Add`.

### Scope boundary

Two loops stay, on purpose:

- **Panel `groupUsage`.** It sums the feed's phase usage for a folded range of completed phases. Which phases fold is
  decided by the panel's `phaseState`, and `run-view` moves that rule into Go. When it does, the feed sends each folded
  range with its usage, and `groupUsage` goes away. Until then, `groupUsage` only adds numbers the rollup already made,
  using the same unknown-cost rule.
- **TUI live versus saved mix.** The dashboard still prefers its live task stats over plan totals. `tui-run-view`
  replaces both with the run view.

### Rejected options

- **Fix each loop in place.** That keeps eight copies of the landed-lane and unknown-cost rules.
- **A shared `add` helper that callers feed field by field.** The rules about which checkpoints and lanes count would
  stay with each caller.
- **Keep `RoleUsage` as a separate type.** It is the same six numbers. A single type with one `Add` keeps role merging
  in one place.
- **Put the rollup in `internal/feed`.** The summary and landing live in `orchestrate` and cannot import `feed`.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes check`, and `good-vibes docs lint` pass.
- **`Usage.Add` table tests:** unknown cost on either side does not move `CostUSD`; `HasCost` is the OR; role maps merge
  by name; the inputs' role maps are not changed after `Add`; a role entry's own `Roles` is ignored.
- **`Run.Usage` table tests** over one hand-built `Run` with a two-lane group, where lane 1 has landed and lane 2 has
  not:
  - Run scope equals `run.Checkpoints` plus lane 2's checkpoints plus lane 2's `InFlight` plus the run cursor's
    `InFlight`. Lane 1's leftover `InFlight` is not counted.
  - Phase scope for lane 1's phase equals its single landed `phase-N` checkpoint.
  - Phase scope for lane 2's phase includes its in-flight window.
  - Task scope for a task in lane 2 equals that task's `task-N` checkpoint. Task scope for lane 1's last task is empty.
  - A checkpoint with `HasCost` false and a nonzero `CostUSD` adds no cost.
  - Lane scope for lane 1 still returns its own totals.
- **Landing:** a lane whose checkpoints have no reported cost lands a `phase-N` checkpoint with `HasCost` false and
  `CostUSD` 0.
- **One window:** during a task, a saved `in_flight.duration_ms` grows with wall-clock time, and the task's checkpoint
  keeps the same meaning. Role entries keep turn time.
- **Surfaces agree:** for the feed golden project (`internal/feed/testdata/project`), the run cost in `status --json`
  equals `Run.Usage(RunScope()).CostUSD`. A summary built from the same run prints the same total. The golden file no
  longer has `run.cost_usd`.
- **Panel:** with a feed at version 2, the telemetry strip shows the `run.usage` cost. A version 1 feed shows the
  version error. Check by hand in Herdr against a live parallel run.

## Risks

- **Old runs show zero spend.** Checkpoints saved with inline fields lose their usage. Accepted by the proposal. A
  person will see `$—` on old runs in `status` and the panel.
- **Phase attribution of the run cursor's window during a group.** An integration turn's in-flight window counts under
  `run.Phase`, while its checkpoint lands under the phase being integrated. The phase numbers can differ for a few
  seconds. Run totals are right. A phase table test pins the current behavior.
- **Task usage disappears for landed phases.** Today the last task of a landed phase shows the whole phase's spend.
  After this change it shows none, and the phase line keeps the total. This is a correctness fix that looks like a loss.
- **Stale panel.** An installed mod at feed version 1 shows a version error until `good-vibes herdr setup` runs. The
  error already says that.
- **Wall-clock window duration.** An in-flight window now grows between turns, including verify time. If a save is
  missed, the number lags until the next save. Checkpoint values do not change meaning.

## TODO

### Phase 1: One usage value in the run record

- [x] Add `orchestrate.Usage` with `Add`, `Record`, `RecordTurn`, and `Empty` in `internal/orchestrate/usage.go`.
      Replace `taskUsageTotals`, `UsageTotals`, `RoleUsage`, `mergeRoles`, and `cloneUsageTotals`. Make
      `Checkpoint.Usage` and `Cursor.InFlight *Usage` the only stored shapes. Keep one open window per task or handoff
      in `Cursor.InFlight`, with its duration set from the window's start time on each save and on close. Cover `Add`
      and the window lifecycle with table tests in `internal/orchestrate/usage_test.go`, and update the state and run
      tests for the new JSON shape.
- [x] Replace `laneTotals` with `LaneState.Usage()` and `addTotals` with `Usage.Add` in landing, integration, and the
      final gate, so a lane with no reported cost lands with `HasCost` false. Update
      `internal/orchestrate/lane_totals_internal_test.go` to pin the unknown-cost case.
- [x] Docs: update the checkpoint and `in_flight` paragraphs under "Handoffs and commits" in
      `docs/concepts/orchestrated-runs.md` for the nested `usage` block and the wall-clock window duration, and run
      `good-vibes docs lint`.

### Phase 2: One rollup for run, phase, lane, and task spend

- [x] Add `Scope`, `RunScope`, `PhaseScope`, `LaneScope`, `TaskScope`, and `Run.Usage` in
      `internal/orchestrate/rollup.go`, with `unlandedLanes` as the only `Group.Lanes[Landed:]` slice and
      `taskCheckpointName` as the only task checkpoint name. Move `Run.LaneApproved` onto `unlandedLanes`. Add the table
      tests from Verification in `internal/orchestrate/rollup_test.go`.
- [x] Make `writeSummaryTotals` and `summaryPhaseTotals` read `Run.Usage`, so a summary counts unlanded lanes and
      in-flight windows the same way as the rollup. Update `internal/orchestrate/summary_test.go` and the "Run summary"
      section of `docs/concepts/orchestrated-runs.md`.

### Phase 3: Feed and panel read the rollup

Parallel: surfaces

- [x] Replace `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` in
      `internal/feed/feed.go` with `Run.Usage` and one `wireUsage` converter. Remove `Run.CostUSD`, set `feed.Version`
      and `FEED_VERSION` in `internal/herdr/mod/feed.js` to 2, and make `runCostValue` in `internal/herdr/mod/panel.js`
      read `run.usage` only. Regenerate `internal/feed/testdata/document.golden.json` and assert in
      `internal/feed/feed_test.go` that run, phase, lane, and role usage equal the rollup for the golden project.
- [x] Docs: update the `status --json` section of `docs/reference/commands.md` (drop `cost_usd` on the run, version 2,
      one live run cost) and the telemetry paragraphs in `docs/guides/herdr.md`, and run `good-vibes docs lint`.

### Phase 4: Dashboard reads one usage shape

Parallel: surfaces

- [ ] Fill `PlanTask.Usage` from `Run.Usage(TaskScope(n))` in `internal/orchestrate/plan.go`, dropping `Duration`,
      `CostUSD`, and `HasCost`. Make `taskStat` and `agentCard` in `internal/tui` hold an `orchestrate.Usage` fed by
      `Record`, and add values with `Usage.Add` in `runCost` and `phaseTotals`. Update
      `internal/orchestrate/plan_test.go` to show a landed phase's last task no longer carries the phase total, and
      update the affected dashboard tests in `internal/tui/tui_test.go`. Update the dashboard plan paragraph in
      "Runners" in `docs/concepts/orchestrated-runs.md`.
