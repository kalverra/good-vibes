# Phase 1: Phase 1: The Checkpoint module, with the lane's writers

## Done

### Task 1: Add the Checkpoint module in `internal/orchestrate/checkpoint.go`: `checkpointKind`, `checkpointWrite`, the `kindRules` table with a reason per rule, and `lane.checkpoint`, with `checkpointRef` moved in. Move `approve` and `checkpointPhaseFix` onto it, and add the table test rows for task (run lane and group lane) and phase fix, including the snapshot failure row.

- Added `internal/orchestrate/checkpoint.go` with `checkpointKind`, `checkpointWrite`, the `kindRules` table, `lane.checkpoint`, and the moved `checkpointRef`.
- Moved `approve` (task kind) and `checkpointPhaseFix` (phase-fix kind) onto the module; both keep their own design ticking, session clearing, save, report, and event work.
- Added `checkpoint_internal_test.go` with table rows for a run-lane task, a group-lane task, a phase fix, and the snapshot failure case, asserting refs, records, step, usage, forecast, and commit calls.

### Task 2: Move `checkpointHandoff` onto the module as the handoff kind. First add a failing test that a handoff re-snapshot refreshes the forecast, then make it pass. Update the "Conflict forecast" section of `docs/reference/run-state.md` to say a re-snapshot also refreshes the forecast.

- Added the `kindHandoff` rule: replace the last checkpoint, keep its usage, refresh the forecast, and commit.
- Replaced `lane.checkpointHandoff` with one `lane.checkpoint` call and deleted the old function.
- Added `TestLaneCheckpointHandoffRefreshesForecast`, which sets a stale forecast, writes a handoff, and asserts the forecast is recomputed with the fixture's base tip and clock.
- Updated the "Conflict forecast" section of `docs/reference/run-state.md` to say a re-snapshot refreshes the forecast.

## Deviations

### Task 1

None. The full `checkpointKind` constant list is in place, but `kindRules` holds only the task and phase-fix rows this task moves; later tasks add the rest.

### Task 2

None. The rule uses `usage: usageNone` rather than a "kept" marker: the replace path never reads the usage source and keeps the last record's usage by construction, so `usageNone` is the only value that applies.

## Open issues

### Task 1

- The replace path (handoff/summary) is implemented in `lane.checkpoint` but has no kind rule yet. It reuses the last ref and message, skips the phase check when `Phase.Number` is zero, keeps the old usage, and updates only Commit and Tree.
- `kindRule.rollback` is implemented for appended records only. The close kind is its only planned user.

### Task 2

- A handoff on a phase other than the last checkpoint's phase returns the zero checkpoint and no error, matching the old behavior.
- A failed handoff snapshot now clears no step, because the module clears the step only after a successful snapshot. The old writer cleared it before the snapshot.

## Next-phase notes

### Task 1

- Handoff should add a `kindHandoff` rule with `replace: true`, `usage: usageNone`, `forecast: true`, and `commit: true`. A handoff on another phase must return the zero checkpoint and no error.
- The snapshot failure row pins that a failed write leaves the step, the record list, the open usage window, and the forecast untouched.
- The group-lane row builds its store over `Run.Group.Lanes[0]`, so `lane.cur()` points into the run record and the ref carries `p<phase>`.

### Task 2

- The summary kind should follow the same shape: `replace: true`, `forecast: true`, `commit: true`, and `usage: usageNone`. `foldSummary` still has its own body.
- `TestLaneCheckpointHandoffRefreshesForecast` writes a file into the fixture worktree so the handoff commit differs from the task commit. Reuse that pattern for replace rows.
- The close and summary step-clear bug fixes from the drift table are still open.

## Files touched

- `docs/decisions/pair-history.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/orchestrate/checkpoint.go`
- `internal/orchestrate/checkpoint_internal_test.go`
- `internal/orchestrate/lane.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.4s, markdown 200ms, test 1m12.4s, tidy 0s, docs 1.3s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
