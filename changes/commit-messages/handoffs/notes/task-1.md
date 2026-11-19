## Done

- Added `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject` and `CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`.
- Added `runner.snapshotRunMetadata` in `internal/orchestrate/run.go` and called it in `runner.setup` right after `implement.Validate` so both new runs and resumed runs populate or backfill `Title`, `Tickets`, and `ADRPath` (via `cfg.DecisionsDir`).
- Added unit and run tests in `internal/orchestrate/state_test.go`, `internal/orchestrate/run_internal_test.go`, and `internal/orchestrate/run_test.go` covering legacy `state.json` loading, `omitempty` serialization, custom/disabled decision dirs, and metadata snapshotting on start and resume.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `Run.Title`, `Run.ADRPath`, and `Run.Tickets` are now populated on `Run` during `setup` (both start and resume), and `Checkpoint.CommitSubject`/`CommitBody` are ready for `CommitPlans` and checkpoint writers.
