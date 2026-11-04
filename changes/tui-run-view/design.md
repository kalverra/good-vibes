# Design: Render the TUI dashboard from the run view

## Context

This change builds on `usage-rollup` (`orchestrate.Usage`, `Run.Usage`) and `run-view` (`internal/runview`: `Load`,
`View`, `Phase`, `Task`, `Lane`, `PhaseState`).

**How the dashboard gets state today.** `good-vibes implement --ui dashboard` builds a `tui.Dashboard`
(`internal/cli/implement.go`) and passes it as `orchestrate.Options.Observer`. The runner sends `orchestrate.Event`
values (`internal/orchestrate/event.go`) from `runner.observe` and `lane.observe`. Every event carries
`Plan []PlanPhase`, which `planFor` (`internal/orchestrate/plan.go`) builds from the design, `run.Checkpoints`, and
`Run.LaneApproved`. `PlanTask` carries `Text`, `Done`, and, after `usage-rollup`, a task `Usage`.

**What the dashboard rebuilds** (`internal/tui/dashboard_events.go`, `dashboard_render.go`):

- `taskDone` marks a task done when its phase number is below `m.phase`. In a parallel group, later phases finish first,
  so this is wrong.
- `taskStats` (`map[taskKey]*taskStat`) keeps a live clock and spend per task from events. `phaseTotals` and
  `taskTotals` prefer a live stat over the plan's saved totals, so a phase line mixes two sources.
- `runCost` sums plan task spend, and when that is empty, falls back to agent cards.
- `lanes` (`map[int]*laneRow`) keeps one row per running lane from events, and drops a row on a lane's
  `EventHandoffDone`.

**What stays event-driven.** Activity lines (`EventLog`), agent cards and their live token speed (`EventUsage`,
`EventWorkerStarted`, `EventReviewDone`), the pipeline stage and passing animation, the inspector, sessions, and turn
timers. The proposal keeps these.

**Import graph.** `runview` imports `orchestrate`. `orchestrate` cannot import `runview`, so an `orchestrate.Event`
cannot carry a `runview.View`. `tui` already imports `orchestrate`, `change`, and `config`, and may import `runview`.
`watch` stays free of `tui`.

**Tests.** `internal/tui/tui_test.go` is 3377 lines with 83 hand-built events. 12 of them set `Plan` to drive progress.

## Approach

### A save trigger in the orchestrator, a view load in the dashboard

The proposal says events carry the run view. Because of the import graph, they carry a trigger instead, and the
dashboard loads the view:

- Add `EventState EventKind = "state"`: "the run record was saved; a display may reload the run view." `runner.save` and
  `runner.saveLane` send it after a successful `Store.Save`, once `r.mu` is released. `observe` takes `eventMu`, so the
  event is never sent while `r.mu` is held. The first save of a new or resumed run sends it too, so the dashboard gets a
  view before the first task.
- Add `DashboardOptions.LoadView func(runID string) (*runview.View, error)`. `internal/cli/implement.go` passes a
  closure over `runview.Load(cfg, dir, slug, runID)`.
- On `EventState`, the model returns a `tea.Cmd` that calls `LoadView(event.RunID)` and posts a `viewMsg`. Loading runs
  in Bubble Tea's command goroutine, so `Observe` never blocks the runner.
- **Coalescing.** The model keeps `viewLoading` and `viewStale`. A trigger during a load only sets `viewStale`. When the
  `viewMsg` arrives, the model stores the view and, if stale, starts one more load. A burst of saves from parallel lanes
  costs at most one load in flight and one queued.
- A failed load keeps the previous view and adds one `gv` activity line. The next trigger retries.

The dashboard reads the same files, through the same code, as `status --json`, so the numbers match by construction.

Rejected: building the view in the orchestrator and attaching it to events. That needs the view types in `orchestrate`
or an `any` field. Putting the types in `orchestrate` reverses `run-view`'s package choice. An `any` field hides the
contract. Also rejected: loading inside a wrapping `Observer` in `cli`. That would read files on the runner's goroutine.

### What renders from the view

| Frame part | Today | After |
| --- | --- | --- |
| HUD `Tasks: d/t` | `planProgress` over `taskDone` | `view.TasksDone`, `view.TasksTotal` |
| HUD `Cost` | `runCost` with two fallbacks | `view.Usage` (`$—` when `!HasCost`) |
| Phase marker (`✓`, `▸`, blank) | `phase.Number < m.phase` | `Phase.State`; `▸` stays on the expanded phase |
| Phase spend and time | `phaseTotals` (live stats plus plan) | `Phase.Usage` |
| Task done | `taskDone` | `Task.Done` |
| Finished task spend and time | `taskTotals` | `Task.Usage` |
| Current task spend | live `taskStat` | the cursor's `InFlight` (`view.InFlight`, or the matching `Lane.InFlight`) |
| Current task clock | live `taskStat` | `taskClock`, a start time set by `EventTaskStarted` |
| Lane rows | event-built `laneRow` map | `view.Lanes` with status `running` |
| Compact plan line | `m.plan` | the view phase that matches `m.phase` |

The expanded phase is still the one named by the latest event (`m.phase`), so the layout and keys do not change. Before
the first view arrives, the header shows the existing `positionLine` fallback, which the frame already uses when it has
no plan.

`taskClock` is the only per-task state left in the model. It is a turn timer: it starts on `EventTaskStarted` and stops
on `EventApproved` or `EventStopped`. Its elapsed time shows only on the current task's row, and it is not saved.

### What goes away

- `orchestrate`: `Event.Plan`, `PlanPhase`, `PlanTask`, `planFor`, `runner.setPlan`, `runner.refreshPlan`, and
  `lane.refreshPlan`. `runner.plan` becomes `runner.phaseNames map[int]string`, set where `setPlan` was called. The
  Herdr display event still needs a phase name, so `planPhaseName` becomes a lookup in that map.
- `tui`: `dashModel.plan`, `taskStats`, `taskKey`, `taskStat`, `beginTaskStat`, `ensureTaskStat`, `addTaskUsage`,
  `finishTaskStat`, `pauseTaskStat`, `taskDone`, `taskTotals`, `phaseTotals`, `planProgress`, `runCost`, `laneRow`,
  `applyLane`, and `phaseTasks`.

### Rejected options

- **Teach the dashboard the run-view rules.** That would be a fifth copy of the progress and phase-state rules.
- **Send a richer plan (tokens, roles, lanes) in events.** That would still be a second builder of the same view, kept
  in step by hand.

## Verification

- `go test ./...`, `golangci-lint run`, `good-vibes check`, and `good-vibes docs lint` pass.
- **Trigger:** an orchestrate test with a recording observer runs a fake sequential task and a two-lane group. It sees
  `EventState` after each save, including lane saves. It never sees one sent while `r.mu` is held: the observer locks
  `r.mu` through a test hook and does not deadlock.
- **Coalescing:** a TUI test sends three `EventState` events while a load is in flight, using a `LoadView` that blocks
  on a channel. It sees exactly two loads. The last view wins.
- **Load failure:** a `LoadView` that errors keeps the previous frame's counts and adds one activity line.
- **Parallel correctness:** from a view where phase 3 is `done` and phase 2 is `active`, the plan marks phase 3 `✓` and
  phase 2 not done, even though the latest event names phase 2.
- **Agreement:** a TUI test loads the parallel-group fixture from `internal/runview/testdata` with `runview.Load`. It
  feeds the view and asserts that the HUD tasks, run cost, phase markers, and phase spend equal the view's values. The
  feed equals the same view by `run-view`'s tests, so the dashboard agrees with `status --json`.
- **Live parts still live:** with no new view, `EventUsage` still moves agent card tokens and speed. `EventLog` still
  adds activity lines. The current task's clock still ticks.
- **Manual:** run a small parallel change with `--ui dashboard` next to `good-vibes status --json` and the Herdr panel.
  Done counts, phase markers, and run spend match after each save.

## Risks

- **Progress lags events by one save.** A task shows done when the save that holds its checkpoint is loaded, a few
  milliseconds after `EventApproved`. The pipeline animation still reacts at once. Acceptable.
- **Spend between saves.** The HUD cost moves on each save, not on each usage delta. Agent cards still move on each
  delta, so card totals can run ahead of the HUD for a moment. Both settle on the next save.
- **Deadlock if `EventState` is sent under `r.mu`.** The trigger test guards this. A hang would show as a frozen run in
  tests.
- **Disk reads during a run.** Each load reads `state.json`, two designs, and the run folder listing. Coalescing keeps
  it to one load at a time. The runner writes `state.json` with `fsx.WriteFileAtomic`, so a load never sees a partial
  file.
- **Test churn.** About a dozen plan-driven tests are rewritten to feed view fixtures. Tests that drive logs, agents,
  and the pipeline keep their events.

## TODO

### Phase 1: Dashboard loads the run view on each save

- [ ] Add `EventState` and send it from `runner.save` and `runner.saveLane` after a successful save, outside `r.mu`. Add
      `DashboardOptions.LoadView` with the coalesced `viewMsg` load in `internal/tui`, and wire it in
      `internal/cli/implement.go` to `runview.Load`. Make the HUD read tasks and run spend from the view, and delete
      `planProgress` and both `runCost` fallbacks. Cover the trigger in `internal/orchestrate` tests and coalescing,
      load failure, and the HUD in `internal/tui/tui_test.go`.

### Phase 2: Plan, phases, tasks, and lanes render from the view

- [ ] Render phase markers, phase spend, task done state, finished task spend, and the compact plan line from the view.
      Show the current task's spend from the cursor's `InFlight` and its time from `taskClock`. Delete `taskStats` and
      its helpers, `taskDone`, `taskTotals`, and `phaseTotals` from `internal/tui`. Delete `Event.Plan`, `PlanPhase`,
      `PlanTask`, `planFor`, `setPlan`, and `refreshPlan` from `internal/orchestrate`, keeping phase names for Herdr
      events in `runner.phaseNames`. Rewrite the plan-driven dashboard tests to feed view fixtures, and add the
      parallel-correctness and agreement tests.
- [ ] Render lane rows from `view.Lanes` and delete `laneRow`, `applyLane`, and `phaseTasks`. Update the lane row tests.
      Update the dashboard paragraphs under "Runners" and the dashboard sentence under "Handoffs and commits" in
      `docs/concepts/orchestrated-runs.md` to say the dashboard renders progress, phase state, and spend from the same
      run view as `status` and `watch`. Run `good-vibes docs lint`.
