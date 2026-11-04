# Phase 1 handoff: One usage value in the run record

## Done

- Added `orchestrate.Usage` in `internal/orchestrate/usage.go` with `Add`, `Record`, `RecordTurn`, and `Empty`. Removed `taskUsageTotals`, `UsageTotals`, `RoleUsage`, `mergeRoles`, and `cloneUsageTotals`.
- Updated `Checkpoint` to store `Usage Usage `json:"usage"`` instead of flattened usage fields. Updated `Cursor.InFlight` to `*Usage `json:"in_flight,omitempty"``.
- Replaced separate task and handoff usage accumulators in `internal/orchestrate/lane.go` with a single in-flight window in `Cursor.InFlight`. Added `beginTask`, `beginHandoff`, `closeWindow`, and `snapshotInFlight`. Window duration is computed from wall-clock time since start on save and close.
- Implemented `LaneState.Usage()` in `internal/orchestrate/group.go`, summing lane checkpoints and in-flight usage with `Usage.Add`. Replaced `laneTotals` and `addTotals` across landing (`landLane`, `saveCheckpoint`), integration (`finishConflictIntegration`, `integrateGroup`, `saveIntegrationCheckpoint`), and the final gate (`finalGate`, `finalFixStep`, `approveFinalGate`, `saveFinalCheckpoint`). A lane with no reported cost now lands with `HasCost` false.
- Added table tests in `internal/orchestrate/usage_test.go` covering `Usage.Add` (including unknown-cost semantics, role map merging, immutability of inputs, and nested role pruning) and window lifecycle wall-clock duration persistence.
- Replaced `lane_totals_internal_test.go` with `internal/orchestrate/lane_usage_internal_test.go` to verify checkpoint and in-flight role merging and unknown-cost handling in `LaneState.Usage()`.
- Updated existing tests across `feed`, `orchestrate`, and testdata fixtures for the nested `usage` JSON structure.
- Updated documentation in `docs/concepts/orchestrated-runs.md` to describe the nested `usage` block and wall-clock window duration.

## Deviations

- None. The implementation followed the design directly.

## Open issues

- Checkpoints in existing runs without a nested `usage` block deserialize with empty usage fields. This is an accepted constraint from the proposal.
- Feed, summary, and dashboard surfaces still calculate spend through their own summing loops; Phase 2 introduces `Run.Usage` to unify these calculations.

## Next-phase notes

- Phase 2 adds `Scope`, `RunScope`, `PhaseScope`, `LaneScope`, `TaskScope`, and `Run.Usage` in `internal/orchestrate/rollup.go`.
- Make `unlandedLanes` the only helper that slices `Group.Lanes[Landed:]`, and move `Run.LaneApproved` onto it.
- Use `taskCheckpointName` as the single task checkpoint name generator.
- Update `writeSummaryTotals` and `summaryPhaseTotals` in `internal/orchestrate/summary.go` to read `Run.Usage`, then update `summary_test.go` and `docs/concepts/orchestrated-runs.md`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/feed/feed.go`
- `internal/feed/testdata/project/good-vibes-runs/20261102-090000-stopped-change/state.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-110000-done-change/state.json`
- `internal/orchestrate/export_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/lane_totals_internal_test.go`
- `internal/orchestrate/lane_usage_internal_test.go`
- `internal/orchestrate/plan.go`
- `internal/orchestrate/plan_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/orchestrate/task_totals.go`
- `internal/orchestrate/usage.go`
- `internal/orchestrate/usage_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3, phase-1-review-2
- Verify: verify passed: lint 4.7s, test 1m25.1s, docs 200ms
- Rounds used: 2 of 2; verify failures: 1
- Nits:
  - phase 1 review: `WindowTestHelper.SnapshotInFlight` in `internal/orchestrate/export_test.go` is now unused (the lifecycle table test calls `Save` instead). Remove it, or use it in a case that checks a snapshot without a save.
  - phase 1 review: the paragraph starting "The final checkpoint of a phase..." in `docs/concepts/orchestrated-runs.md` leaves `...shows the same numbers for` on a very long line. Reflow it for readability.
