---
slug: usage-rollup
run: 20261104-175346-usage-rollup
outcome: done
generated: 2026-11-04T20:18:54Z
---

# Run summary: usage-rollup

## Outcome

- Status: done
- Branch: usage-rollup
- Final verdict: claude@claude-sonnet-5-5 approved (blockers: 0, nits: 7)

## Totals

- Tasks: 8 of 8
- Phases: 4
- Checkpoints: 11
- Duration: 1h14m
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: One usage value in the run record

Tasks:

- [x] Add `orchestrate.Usage` with `Add`, `Record`, `RecordTurn`, and `Empty` in `internal/orchestrate/usage.go`. Replace `taskUsageTotals`, `UsageTotals`, `RoleUsage`, `mergeRoles`, and `cloneUsageTotals`. Make `Checkpoint.Usage` and `Cursor.InFlight *Usage` the only stored shapes. Keep one open window per task or handoff in `Cursor.InFlight`, with its duration set from the window's start time on each save and on close. Cover `Add` and the window lifecycle with table tests in `internal/orchestrate/usage_test.go`, and update the state and run tests for the new JSON shape.
- [x] Replace `laneTotals` with `LaneState.Usage()` and `addTotals` with `Usage.Add` in landing, integration, and the final gate, so a lane with no reported cost lands with `HasCost` false. Update `internal/orchestrate/lane_totals_internal_test.go` to pin the unknown-cost case.
- [x] Docs: update the checkpoint and `in_flight` paragraphs under "Handoffs and commits" in `docs/concepts/orchestrated-runs.md` for the nested `usage` block and the wall-clock window duration, and run `good-vibes docs lint`.

Phase totals: 4 checkpoints, 21m8s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2, task-3, phase-1-review-2 Review fixes: 1 Integration checks: 0

#### Done

- Added `orchestrate.Usage` in `internal/orchestrate/usage.go` with `Add`, `Record`, `RecordTurn`, and `Empty`. Removed `taskUsageTotals`, `UsageTotals`, `RoleUsage`, `mergeRoles`, and `cloneUsageTotals`.
- Updated `Checkpoint` to store `Usage Usage `json:"usage"`` instead of flattened usage fields. Updated `Cursor.InFlight` to `*Usage `json:"in_flight,omitempty"``.
- Replaced separate task and handoff usage accumulators in `internal/orchestrate/lane.go` with a single in-flight window in `Cursor.InFlight`. Added `beginTask`, `beginHandoff`, `closeWindow`, and `snapshotInFlight`. Window duration is computed from wall-clock time since start on save and close.
- Implemented `LaneState.Usage()` in `internal/orchestrate/group.go`, summing lane checkpoints and in-flight usage with `Usage.Add`. Replaced `laneTotals` and `addTotals` across landing (`landLane`, `saveCheckpoint`), integration (`finishConflictIntegration`, `integrateGroup`, `saveIntegrationCheckpoint`), and the final gate (`finalGate`, `finalFixStep`, `approveFinalGate`, `saveFinalCheckpoint`). A lane with no reported cost now lands with `HasCost` false.
- Added table tests in `internal/orchestrate/usage_test.go` covering `Usage.Add` (including unknown-cost semantics, role map merging, immutability of inputs, and nested role pruning) and window lifecycle wall-clock duration persistence.
- Replaced `lane_totals_internal_test.go` with `internal/orchestrate/lane_usage_internal_test.go` to verify checkpoint and in-flight role merging and unknown-cost handling in `LaneState.Usage()`.
- Updated existing tests across `feed`, `orchestrate`, and testdata fixtures for the nested `usage` JSON structure.
- Updated documentation in `docs/concepts/orchestrated-runs.md` to describe the nested `usage` block and wall-clock window duration.

### Phase 2: One rollup for run, phase, lane, and task spend

Tasks:

- [x] Add `Scope`, `RunScope`, `PhaseScope`, `LaneScope`, `TaskScope`, and `Run.Usage` in `internal/orchestrate/rollup.go`, with `unlandedLanes` as the only `Group.Lanes[Landed:]` slice and `taskCheckpointName` as the only task checkpoint name. Move `Run.LaneApproved` onto `unlandedLanes`. Add the table tests from Verification in `internal/orchestrate/rollup_test.go`.
- [x] Make `writeSummaryTotals` and `summaryPhaseTotals` read `Run.Usage`, so a summary counts unlanded lanes and in-flight windows the same way as the rollup. Update `internal/orchestrate/summary_test.go` and the "Run summary" section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 14m59s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

- Added `Scope`, `RunScope`, `PhaseScope`, `LaneScope`, `TaskScope`, and `Run.Usage` in `internal/orchestrate/rollup.go`.
- Added unexported `taskCheckpointName` and `unlandedLanes` helpers to centralize checkpoint naming and `Group.Lanes[Landed:]` slicing in one place. Moved `Run.LaneApproved` in `internal/orchestrate/state.go` to use `unlandedLanes`.
- Implemented `(run *Run) Usage(scope Scope) Usage` covering `RunScope`, `PhaseScope`, `LaneScope`, and `TaskScope`:
  - Run scope aggregates `run.Checkpoints`, unlanded lanes' checkpoints and in-flight usage, and `run.InFlight`, ignoring landed lanes' leftover in-flight windows.
  - Phase scope aggregates matching checkpoints from `run.Checkpoints` and unlanded lanes, along with lane or run in-flight windows matching the target phase.
  - Lane scope returns `Group.Lanes[index].Usage()`.
  - Task scope aggregates checkpoints matching `taskCheckpointName(global)` across `run.Checkpoints` and unlanded lanes.
- Added comprehensive table tests in `internal/orchestrate/rollup_test.go` verifying all scopes against mixed landed/unlanded parallel groups, unknown-cost rules, and out-of-range lane lookups.
- Updated `writeSummaryTotals` and `summaryPhaseTotals` in `internal/orchestrate/summary.go` to compute totals using `run.Usage(RunScope())` and `run.Usage(PhaseScope(phase))`.
- Updated `internal/orchestrate/summary_test.go` with `TestBuildSummaryCountsUnlandedLanesAndInFlight` verifying that summaries include unlanded lanes and in-flight windows.
- Updated the "Run summary" section of `docs/concepts/orchestrated-runs.md` to document that duration, cost, and tokens come from the usage rollup.

### Phase 3: Feed and panel read the rollup

Tasks:

- [x] Replace `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` in `internal/feed/feed.go` with `Run.Usage` and one `wireUsage` converter. Remove `Run.CostUSD`, set `feed.Version` and `FEED_VERSION` in `internal/herdr/mod/feed.js` to 2, and make `runCostValue` in `internal/herdr/mod/panel.js` read `run.usage` only. Regenerate `internal/feed/testdata/document.golden.json` and assert in `internal/feed/feed_test.go` that run, phase, lane, and role usage equal the rollup for the golden project.
- [x] Docs: update the `status --json` section of `docs/reference/commands.md` (drop `cost_usd` on the run, version 2, one live run cost) and the telemetry paragraphs in `docs/guides/herdr.md`, and run `good-vibes docs lint`.

Phase totals: 2 checkpoints, 11m17s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

- Replaced `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` in `internal/feed/feed.go` with `Run.Usage` calls (`RunScope`, `PhaseScope`, and `LaneScope`) and a single `wireUsage` converter.
- Removed `Run.CostUSD` on the feed wire, leaving `Usage.CostUSD` as the single run spend figure.
- Bumped `feed.Version` to 2 and updated `FEED_VERSION` in `internal/herdr/mod/feed.js` to 2.
- Updated `runCostValue` in `internal/herdr/mod/panel.js` to read spend from `run.usage` only, removing fallback to `run.cost_usd`.
- Updated `internal/cli/cli_test.go` to assert feed version 2.
- Regenerated `internal/feed/testdata/document.golden.json` and added `TestGoldenUsageMatchesRollup` in `internal/feed/feed_test.go` asserting run, phase, lane, and role usage match the rollup for the golden project.
- Updated `docs/reference/commands.md` (`status --json` schema at version 2, dropped `cost_usd`, live run spend) and `docs/guides/herdr.md` (telemetry strip spend sourced from the rollup).

### Phase 4: Dashboard reads one usage shape

Tasks:

- [x] Fill `PlanTask.Usage` from `Run.Usage(TaskScope(n))` in `internal/orchestrate/plan.go`, dropping `Duration`, `CostUSD`, and `HasCost`. Make `taskStat` and `agentCard` in `internal/tui` hold an `orchestrate.Usage` fed by `Record`, and add values with `Usage.Add` in `runCost` and `phaseTotals`. Update `internal/orchestrate/plan_test.go` to show a landed phase's last task no longer carries the phase total, and update the affected dashboard tests in `internal/tui/tui_test.go`. Update the dashboard plan paragraph in "Runners" in `docs/concepts/orchestrated-runs.md`.

Phase totals: 3 checkpoints, 27m20s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-8, phase-4-review-2, final Review fixes: 1 Integration checks: 0

#### Done

- Updated `PlanTask` in `internal/orchestrate/plan.go` to hold `Usage orchestrate.Usage`, removing `Duration`, `CostUSD`, and `HasCost`. Added `Usage` to `PlanPhase`.
- Populated `PlanTask.Usage` using `run.Usage(TaskScope(global))` and `PlanPhase.Usage` using `run.Usage(PhaseScope(phase.Number))` in `planFor`.
- Updated `taskStat` and `agentCard` in `internal/tui/dashboard.go` to store `orchestrate.Usage` instead of loose token, cost, and duration fields.
- Updated event handling in `internal/tui/dashboard_events.go` to feed `taskStat.usage` and `agentCard.usage` via `Record` and `RecordTurn`.
- Updated `runCost` and `phaseTotals` in `internal/tui/dashboard_render.go` to sum usage values with `Usage.Add`.
- Updated `internal/orchestrate/plan_test.go` to assert that landed phase tasks no longer carry the full phase spend, and that phase usage reflects the phase total.
- Updated `internal/tui/tui_test.go` for the `PlanTask.Usage` and `agentCard.usage` structures, and added `TestDashboardPlanShowsLandedPhaseTotalsAfterResume`.
- Updated the dashboard plan documentation under "Runners" in `docs/concepts/orchestrated-runs.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open blockers: none

## Open nits

### phase 1 review

- `WindowTestHelper.SnapshotInFlight` in `internal/orchestrate/export_test.go` is now unused (the lifecycle table test calls `Save` instead). Remove it, or use it in a case that checks a snapshot without a save.
- the paragraph starting "The final checkpoint of a phase..." in `docs/concepts/orchestrated-runs.md` leaves `...shows the same numbers for` on a very long line. Reflow it for readability.

### phase 2 review

- `Run.Usage` and `Scope`'s comments in `internal/orchestrate/rollup.go` do not state the rules a caller needs: run, phase, and task scopes skip landed lanes, lane scope includes them, and task scope ignores in-flight windows. Put those invariants in the exported interface comments instead of leaving them only on the unexported `unlandedLanes`.
- `TestBuildSummaryCountsUnlandedLanesAndInFlight` in `internal/orchestrate/summary_test.go` builds a run with `Status: Done` and an unlanded lane. A real done run clears its group (`group.go`), so the fixture mixes two states that cannot coexist. `Status: Stopped` would match the case the test describes.

### phase 3 review

- `internal/feed/feed_test.go` `testWireUsage` mirrors `wireUsage` line for line, so the new golden test cannot catch a wrong conversion in that helper; the concrete values in `TestBuildTelemetryRollups` cover the gap today.

### phase 4 review

- The `planFor` interface comment (`internal/orchestrate/plan.go:7`) still says the plan is built from "the totals saved on completed task checkpoints", but it now also fills `PlanPhase.Usage` from `Run.Usage(PhaseScope(n))`. Update the comment so it names both the per-task checkpoints and the phase rollup.

### final review

- `r.stop` in `internal/orchestrate/run.go` snapshots only `r.seq`'s in-flight window. A stop during a parallel group saves lane windows with a stale `duration_ms` until the next lane save. Snapshot the group lanes too, or note that the lag is accepted.
- `Usage.Add`, `mergeRoleEntry`, and `Usage.Record` repeat the same "add scalars, skip cost when `HasCost` is false" logic in `internal/orchestrate/usage.go`. Let `Add` build role entries through one scalar helper.
- `unlandedLanes` in `internal/orchestrate/rollup.go` has a `Landed < 0` branch that cannot happen. Drop it, or clamp once at the top.
- `r.report` in `internal/orchestrate/run.go` gained an `Stdout != nil` guard. It exists for the test helper and is not part of this change's goals. Move the guard into `NewWindowTestHelper` (give it a real writer) instead.
- `planFor`'s comment in `internal/orchestrate/plan.go` and `export_test.go`'s unused `SnapshotInFlight` helper are left over from phase reviews. Tidy both.
- `TestBuildSummaryCountsUnlandedLanesAndInFlight` should use `Status: Stopped`. A done run clears its group, so `Done` with an unlanded lane cannot occur.
- the TUI `phaseTotals` and `runCost` fallbacks to `phase.Usage` only apply when no task carries cost or time. A phase with some task spend plus a review-fix or integration checkpoint will under-report in the dashboard compared with the feed. This matches the design's "scope boundary", so record it for `tui-run-view`.
