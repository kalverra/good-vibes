# Task 2: Move `checkpointHandoff` onto the module as the handoff kind

## Done

- Added the `kindHandoff` rule: replace the last checkpoint, keep its usage, refresh the forecast, and commit.
- Replaced `lane.checkpointHandoff` with one `lane.checkpoint` call and deleted the old function.
- Added `TestLaneCheckpointHandoffRefreshesForecast`, which sets a stale forecast, writes a handoff, and asserts the forecast is recomputed with the fixture's base tip and clock.
- Updated the "Conflict forecast" section of `docs/reference/run-state.md` to say a re-snapshot refreshes the forecast.

## Deviations

None. The rule uses `usage: usageNone` rather than a "kept" marker: the replace path never reads the usage source and keeps the last record's usage by construction, so `usageNone` is the only value that applies.

## Open issues

- A handoff on a phase other than the last checkpoint's phase returns the zero checkpoint and no error, matching the old behavior.
- A failed handoff snapshot now clears no step, because the module clears the step only after a successful snapshot. The old writer cleared it before the snapshot.

## Next-phase notes

- The summary kind should follow the same shape: `replace: true`, `forecast: true`, `commit: true`, and `usage: usageNone`. `foldSummary` still has its own body.
- `TestLaneCheckpointHandoffRefreshesForecast` writes a file into the fixture worktree so the handoff commit differs from the task commit. Reuse that pattern for replace rows.
- The close and summary step-clear bug fixes from the drift table are still open.

## Commit

Fold handoffs into the checkpoint writer

Handoffs re-snapshotted a phase's last checkpoint but skipped the forecast, so the saved forecast described a tree that no longer existed. The handoff kind now refreshes it like every other write.
