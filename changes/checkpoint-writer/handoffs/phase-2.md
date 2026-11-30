# Phase 2: Phase 2: The runner's writers move onto the module

## Done

### Task 3: Move landing, integration, sync, and final onto the module and delete `saveCheckpoint`, `saveSyncCheckpoint`, and `saveFinalCheckpoint`; integration naming and the sync ref suffix move into the module. Add the table rows for these kinds, including the sync row that refreshes nothing and commits nothing.

- Added the `kindLanding`, `kindIntegration`, `kindSync`, and `kindFinal` rules: given usage, no commit for the first
  three, and every kind except sync refreshes the forecast.
- Moved integration naming (`integrationCheckpointName`, `checkpointNamed`) and the sync ref suffix into the module.
- Deleted `saveCheckpoint`, `saveSyncCheckpoint`, and `saveFinalCheckpoint`; landing, integration, sync, and final each
  make one `lane.checkpoint` call now.
- Added `TestLaneCheckpointRunnerKinds`, which pins each runner kind's name, ref, phase, task, message, note, usage,
  forecast, and commit count.

### Task 4: Move `recordClose` and `foldSummary` onto the module as the close and summary kinds. First add a failing test that the record saved after auto-close has an empty step, then make it pass. Add the close rollback row, the task-keeps-its-record row, and the empty summary row. Add a short "Checkpoint kinds" paragraph to `docs/concepts/orchestrated-runs.md` near the checkpoint usage section, naming the kinds and which ones commit at once, and add the term **Checkpoint kind** to `GLOSSARY.md`.

- Added the `kindClose` and `kindSummary` rules: close writes no usage, refreshes the forecast, commits at once, sets
  `Close`, and rolls its record back on a failed commit; summary re-snapshots the last record, keeps its usage, refreshes
  the forecast, and commits.
- `recordClose` and `foldSummary` each make one `lane.checkpoint` call now; their snapshot, record, step, forecast, and
  materialize bodies are gone.
- Added `TestRecordCloseClearsStep` (it failed with `closeout` before the move) plus rows for close, close rollback,
  task-keeps-its-record, empty summary, and summary forecast/usage.
- Added the "Checkpoint kinds" paragraph to `docs/concepts/orchestrated-runs.md` and **Checkpoint kind** to
  `GLOSSARY.md`.

## Deviations

### Task 3

- Sync records its name as `sync` but its ref as `sync-<short target>`, so the module needed a separate ref-name step
  (`checkpointRefName`) beyond the single "Name and ref" column. The design's column already names both, but the earlier
  module code used one string for both.
- `saveIntegrationCheckpoint` stays as a thin wrapper around the module, because the task names only the three writers
  to delete and the wrapper still owns the integration report line.

### Task 4

- `recordClose` stays as a thin wrapper around the module, like `saveIntegrationCheckpoint`; `autoClose` still owns the
  `Plan.Apply` callback and passes the `closing.Result` through.
- The docs budget for `orchestrated-runs.md` rises from 1290 to 1295 lines so the required paragraph fits. The reason
  line names the checkpoint kinds.
- The close phase is computed inside the module's `checkpointPhase` through `closeCheckpointPhase`, so the module keeps
  its single phase decision seam.

## Open issues

### Task 3

- `recordClose` and `foldSummary` are the last writers off the module. Both still set or keep the step themselves.
- Runner kinds now clear the step through `l.setStep("")`, which takes the recorder's run lock, instead of assigning
  `r.run.Step` directly. The sync, group, final, and auto-close tests pass under `-race`.

### Task 4

- None. The close and summary step-clear bugs from the drift table are fixed and pinned by tests.

## Next-phase notes

### Task 3

- The close kind should use `closeCheckpointPhase(run, todo)` for its phase and `usageNone`, with `close: true`,
  `forecast: true`, `commit: true`, and `rollback: true`.
- The summary kind should use `replace: true`, `forecast: true`, `commit: true`, and `usageNone`; `foldSummary` still has
  its own body.
- `checkpointNamed` now lives in `checkpoint.go`; `final.go` still calls it to avoid a second final checkpoint.
- The close and summary step-clear bug fixes from the drift table are still open.

### Task 4

- No later task in the design. The module owns every checkpoint writer now; the remaining work is verification and close.
- `TestLaneCheckpointRunnerKinds` carries the close row alongside landing, integration, sync, and final, so a new kind
  should extend that table rather than add a writer.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/checkpoint.go`
- `internal/orchestrate/checkpoint_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/sync.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 8.6s, markdown 100ms, test 1m14.6s, tidy 0s, docs 1.2s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
