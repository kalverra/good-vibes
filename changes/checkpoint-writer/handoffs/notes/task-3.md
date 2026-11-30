# Task 3: Move landing, integration, sync, and final onto the module

## Done

- Added the `kindLanding`, `kindIntegration`, `kindSync`, and `kindFinal` rules: given usage, no commit for the first
  three, and every kind except sync refreshes the forecast.
- Moved integration naming (`integrationCheckpointName`, `checkpointNamed`) and the sync ref suffix into the module.
- Deleted `saveCheckpoint`, `saveSyncCheckpoint`, and `saveFinalCheckpoint`; landing, integration, sync, and final each
  make one `lane.checkpoint` call now.
- Added `TestLaneCheckpointRunnerKinds`, which pins each runner kind's name, ref, phase, task, message, note, usage,
  forecast, and commit count.

## Deviations

- Sync records its name as `sync` but its ref as `sync-<short target>`, so the module needed a separate ref-name step
  (`checkpointRefName`) beyond the single "Name and ref" column. The design's column already names both, but the earlier
  module code used one string for both.
- `saveIntegrationCheckpoint` stays as a thin wrapper around the module, because the task names only the three writers
  to delete and the wrapper still owns the integration report line.

## Open issues

- `recordClose` and `foldSummary` are the last writers off the module. Both still set or keep the step themselves.
- Runner kinds now clear the step through `l.setStep("")`, which takes the recorder's run lock, instead of assigning
  `r.run.Step` directly. The sync, group, final, and auto-close tests pass under `-race`.

## Next-phase notes

- The close kind should use `closeCheckpointPhase(run, todo)` for its phase and `usageNone`, with `close: true`,
  `forecast: true`, `commit: true`, and `rollback: true`.
- The summary kind should use `replace: true`, `forecast: true`, `commit: true`, and `usageNone`; `foldSummary` still has
  its own body.
- `checkpointNamed` now lives in `checkpoint.go`; `final.go` still calls it to avoid a second final checkpoint.
- The close and summary step-clear bug fixes from the drift table are still open.

## Commit

Move runner writers onto the checkpoint module

Landing, integration, sync, and final each built their own ref and chose their own step, usage, forecast, and commit,
which is where the drift started. They now read those choices from the module's kind table, so landing and integration
still defer the commit to the group end and sync still defers to the base move.
