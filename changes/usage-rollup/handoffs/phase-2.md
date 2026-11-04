# Phase 2 handoff: One rollup for run, phase, lane, and task spend

## Done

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

## Deviations

- None. The implementation followed the design directly.

## Open issues

- Feed, panel, and TUI surfaces still calculate usage via their own summing logic and will be migrated to `Run.Usage` in Phases 3 and 4.
- In-flight integration windows attribute to `run.Phase` during parallel groups until the checkpoint lands under the phase being integrated (noted risk in the design).

## Next-phase notes

- Phase 3 is a parallel track ("Feed and panel read the rollup"):
  - Replace `scopeUsage`, `runUsage`, `phaseUsage`, `laneUsage`, `runCost`, and `roleUsagePointer` in `internal/feed/feed.go` with `Run.Usage` and a single `wireUsage` converter.
  - Remove `Run.CostUSD` on the feed wire, bump `feed.Version` and `FEED_VERSION` in `internal/herdr/mod/feed.js` to 2, and update `runCostValue` in `internal/herdr/mod/panel.js` to read `run.usage` only.
  - Regenerate `internal/feed/testdata/document.golden.json` and verify with assertions in `internal/feed/feed_test.go`.
  - Update docs in `docs/reference/commands.md` and `docs/guides/herdr.md`, and run `good-vibes docs lint`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/rollup.go`
- `internal/orchestrate/rollup_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: lint 1.4s, test 38.4s, docs 0s
- Rounds used: 1 of 2; verify failures: 0
- Nits:
  - phase 1 review: `WindowTestHelper.SnapshotInFlight` in `internal/orchestrate/export_test.go` is now unused (the lifecycle table test calls `Save` instead). Remove it, or use it in a case that checks a snapshot without a save.
  - phase 1 review: the paragraph starting "The final checkpoint of a phase..." in `docs/concepts/orchestrated-runs.md` leaves `...shows the same numbers for` on a very long line. Reflow it for readability.
  - phase 2 review: `Run.Usage` and `Scope`'s comments in `internal/orchestrate/rollup.go` do not state the rules a caller needs: run, phase, and task scopes skip landed lanes, lane scope includes them, and task scope ignores in-flight windows. Put those invariants in the exported interface comments instead of leaving them only on the unexported `unlandedLanes`.
  - phase 2 review: `TestBuildSummaryCountsUnlandedLanesAndInFlight` in `internal/orchestrate/summary_test.go` builds a run with `Status: Done` and an unlanded lane. A real done run clears its group (`group.go`), so the fixture mixes two states that cannot coexist. `Status: Stopped` would match the case the test describes.
