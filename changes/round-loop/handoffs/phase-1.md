# Phase 1: Phase 1: The round loop runs tasks

## Done

### Task 1: Record the round trace golden from today's code for the four scenarios, then add `round.go` with `runRounds`, `roundSpec`, `localStage`, `fileFeedback`, and `l.active` (read first by `budgets` and `maxVerifyFails`), and move `lane.task` onto it. Add `round_test.go` table tests for stops, entry stages, saves, and the sink calls. The golden and every existing run test pass unchanged. Add "Round loop" to `GLOSSARY.md`.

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

### Task 1

- `stageStore` includes `persists() bool` (false for `localStage`), so `runRounds` only calls `spec.save()` on the verify-to-review transition when the stage store persists across stops (for `gateStage` in Phase 4).
- `localStage` already supports an `onSet func(roundStage)` hook for `phaseFixTurn` in Phase 2 to keep `Cursor.PhaseReview` in sync.

## Files touched

- `GLOSSARY.md`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/round_test.go`
- `internal/orchestrate/round_trace_test.go`
- `internal/orchestrate/testdata/round_trace/final_gate_verify_fix_review_approve.json`
- `internal/orchestrate/testdata/round_trace/parallel_group_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/phase_review_then_fix_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/task_verify_then_review.json`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint reused, test 1m7.5s, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 1
