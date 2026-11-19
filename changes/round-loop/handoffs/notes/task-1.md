# Task 1

## Done

- Recorded the four-scenario round trace golden in `internal/orchestrate/round_trace_test.go` and `internal/orchestrate/testdata/round_trace/*.json` before moving any loop.
- Added `internal/orchestrate/round.go` with `runRounds`, `roundSpec`, `stageStore`/`localStage`, and `feedbackSink`/`fileFeedback`.
- Added `l.active` on `lane` in `internal/orchestrate/lane.go`, read first by `l.budgets()` and `l.maxVerifyFails()`, and moved `lane.task` onto `runRounds`.
- Added table tests in `internal/orchestrate/round_test.go` covering stops, entry stages, saves, sink calls, and `l.active` cleanup.
- Added "Round loop" to `GLOSSARY.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `stageStore` includes `persists() bool` (false for `localStage`), so `runRounds` only calls `spec.save()` on the verify-to-review transition when the stage store persists across stops (for `gateStage` in Phase 4).
- `localStage` already supports an `onSet func(roundStage)` hook for `phaseFixTurn` in Phase 2 to keep `Cursor.PhaseReview` in sync.
