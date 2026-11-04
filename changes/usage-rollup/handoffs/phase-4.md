# Phase 4 handoff: Dashboard reads one usage shape

## Done

- Updated `PlanTask` in `internal/orchestrate/plan.go` to hold `Usage orchestrate.Usage`, removing `Duration`, `CostUSD`, and `HasCost`. Added `Usage` to `PlanPhase`.
- Populated `PlanTask.Usage` using `run.Usage(TaskScope(global))` and `PlanPhase.Usage` using `run.Usage(PhaseScope(phase.Number))` in `planFor`.
- Updated `taskStat` and `agentCard` in `internal/tui/dashboard.go` to store `orchestrate.Usage` instead of loose token, cost, and duration fields.
- Updated event handling in `internal/tui/dashboard_events.go` to feed `taskStat.usage` and `agentCard.usage` via `Record` and `RecordTurn`.
- Updated `runCost` and `phaseTotals` in `internal/tui/dashboard_render.go` to sum usage values with `Usage.Add`.
- Updated `internal/orchestrate/plan_test.go` to assert that landed phase tasks no longer carry the full phase spend, and that phase usage reflects the phase total.
- Updated `internal/tui/tui_test.go` for the `PlanTask.Usage` and `agentCard.usage` structures, and added `TestDashboardPlanShowsLandedPhaseTotalsAfterResume`.
- Updated the dashboard plan documentation under "Runners" in `docs/concepts/orchestrated-runs.md`.

## Deviations

- None. The implementation followed the design directly.

## Open issues

- In-flight integration windows attribute to `run.Phase` during parallel groups until the checkpoint lands under the phase being integrated. This is a known timing characteristic documented in the design risks.

## Next-phase notes

- None. Phase 4 is the final phase of this change. The change is ready for closeout.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/event.go`
- `internal/orchestrate/plan.go`
- `internal/orchestrate/plan_test.go`
- `internal/orchestrate/run_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-8, phase-4-review-2
- Verify: verify passed: lint 1.6s, test 39.9s, docs 0s
- Rounds used: 2 of 2; verify failures: 0
- Nits:
  - phase 1 review: `WindowTestHelper.SnapshotInFlight` in `internal/orchestrate/export_test.go` is now unused (the lifecycle table test calls `Save` instead). Remove it, or use it in a case that checks a snapshot without a save.
  - phase 1 review: the paragraph starting "The final checkpoint of a phase..." in `docs/concepts/orchestrated-runs.md` leaves `...shows the same numbers for` on a very long line. Reflow it for readability.
  - phase 2 review: `Run.Usage` and `Scope`'s comments in `internal/orchestrate/rollup.go` do not state the rules a caller needs: run, phase, and task scopes skip landed lanes, lane scope includes them, and task scope ignores in-flight windows. Put those invariants in the exported interface comments instead of leaving them only on the unexported `unlandedLanes`.
  - phase 2 review: `TestBuildSummaryCountsUnlandedLanesAndInFlight` in `internal/orchestrate/summary_test.go` builds a run with `Status: Done` and an unlanded lane. A real done run clears its group (`group.go`), so the fixture mixes two states that cannot coexist. `Status: Stopped` would match the case the test describes.
  - phase 3 review: `internal/feed/feed_test.go` `testWireUsage` mirrors `wireUsage` line for line, so the new golden test cannot catch a wrong conversion in that helper; the concrete values in `TestBuildTelemetryRollups` cover the gap today.
  - phase 4 review: The `planFor` interface comment (`internal/orchestrate/plan.go:7`) still says the plan is built from "the totals saved on completed task checkpoints", but it now also fills `PlanPhase.Usage` from `Run.Usage(PhaseScope(n))`. Update the comment so it names both the per-task checkpoints and the phase rollup.
