# Phase 3 handoff: Feed and panel read the rollup

## Done

- Replaced `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` in `internal/feed/feed.go` with `Run.Usage` calls (`RunScope`, `PhaseScope`, and `LaneScope`) and a single `wireUsage` converter.
- Removed `Run.CostUSD` on the feed wire, leaving `Usage.CostUSD` as the single run spend figure.
- Bumped `feed.Version` to 2 and updated `FEED_VERSION` in `internal/herdr/mod/feed.js` to 2.
- Updated `runCostValue` in `internal/herdr/mod/panel.js` to read spend from `run.usage` only, removing fallback to `run.cost_usd`.
- Updated `internal/cli/cli_test.go` to assert feed version 2.
- Regenerated `internal/feed/testdata/document.golden.json` and added `TestGoldenUsageMatchesRollup` in `internal/feed/feed_test.go` asserting run, phase, lane, and role usage match the rollup for the golden project.
- Updated `docs/reference/commands.md` (`status --json` schema at version 2, dropped `cost_usd`, live run spend) and `docs/guides/herdr.md` (telemetry strip spend sourced from the rollup).

## Deviations

- None. The implementation followed the design directly.

## Open issues

- The TUI dashboard still calculates spend using separate fields in `taskStat` and `agentCard`, and summing loops in `runCost` and `phaseTotals`. Phase 4 migrates the dashboard to `orchestrate.Usage`.
- In-flight integration windows attribute to `run.Phase` during parallel groups until the checkpoint lands under the phase being integrated.

## Next-phase notes

- Phase 4 is "Dashboard reads one usage shape":
  - Populate `PlanTask.Usage` from `Run.Usage(TaskScope(n))` in `internal/orchestrate/plan.go`, dropping `Duration`, `CostUSD`, and `HasCost`.
  - Update `taskStat` and `agentCard` in `internal/tui` to hold an `orchestrate.Usage` updated via `Record`.
  - Replace custom summing loops in `runCost` and `phaseTotals` in `internal/tui/dashboard_render.go` with `Usage.Add`.
  - Update `internal/orchestrate/plan_test.go` to verify that a landed phase's last task no longer carries the phase total.
  - Update dashboard tests in `internal/tui/tui_test.go`.
  - Update the dashboard plan documentation in `docs/concepts/orchestrated-runs.md`.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/cli/cli_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/panel.js`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
- Nits:
  - phase 1 review: `WindowTestHelper.SnapshotInFlight` in `internal/orchestrate/export_test.go` is now unused (the lifecycle table test calls `Save` instead). Remove it, or use it in a case that checks a snapshot without a save.
  - phase 1 review: the paragraph starting "The final checkpoint of a phase..." in `docs/concepts/orchestrated-runs.md` leaves `...shows the same numbers for` on a very long line. Reflow it for readability.
  - phase 2 review: `Run.Usage` and `Scope`'s comments in `internal/orchestrate/rollup.go` do not state the rules a caller needs: run, phase, and task scopes skip landed lanes, lane scope includes them, and task scope ignores in-flight windows. Put those invariants in the exported interface comments instead of leaving them only on the unexported `unlandedLanes`.
  - phase 2 review: `TestBuildSummaryCountsUnlandedLanesAndInFlight` in `internal/orchestrate/summary_test.go` builds a run with `Status: Done` and an unlanded lane. A real done run clears its group (`group.go`), so the fixture mixes two states that cannot coexist. `Status: Stopped` would match the case the test describes.
  - phase 3 review: `internal/feed/feed_test.go` `testWireUsage` mirrors `wireUsage` line for line, so the new golden test cannot catch a wrong conversion in that helper; the concrete values in `TestBuildTelemetryRollups` cover the gap today.
