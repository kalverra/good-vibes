# Task 4: Move close and summary onto the module

## Done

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

- `recordClose` stays as a thin wrapper around the module, like `saveIntegrationCheckpoint`; `autoClose` still owns the
  `Plan.Apply` callback and passes the `closing.Result` through.
- The docs budget for `orchestrated-runs.md` rises from 1290 to 1295 lines so the required paragraph fits. The reason
  line names the checkpoint kinds.
- The close phase is computed inside the module's `checkpointPhase` through `closeCheckpointPhase`, so the module keeps
  its single phase decision seam.

## Open issues

- None. The close and summary step-clear bugs from the drift table are fixed and pinned by tests.

## Next-phase notes

- No later task in the design. The module owns every checkpoint writer now; the remaining work is verification and close.
- `TestLaneCheckpointRunnerKinds` carries the close row alongside landing, integration, sync, and final, so a new kind
  should extend that table rather than add a writer.

## Commit

Move close and summary onto checkpoint module

The close and summary writers still chose their own step, forecast, and commit, which left the record saved after
auto-close holding a stale `closeout` step. Reading those choices from the module's kind table fixes the drift and makes
every checkpoint writer follow one path.
