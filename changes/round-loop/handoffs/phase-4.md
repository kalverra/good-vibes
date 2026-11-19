# Phase 4: Phase 4: The final gate runs on the loop

## Done

### Task 4: Add `gateStage` and `gateFeedback`, and move `finalGate` and its three step funcs onto `runRounds` with the final verify config, `final.verify.max_fails`, and `highLevelIssues` in the review outcome. Delete `l.budget` and `l.failsLimit`. Add table tests for entry at each saved gate stage and for the gate sink clearing after the fix turn. The golden and the final gate tests pass unchanged. Docs: in `docs/concepts/orchestrated-runs.md` "The loop", say that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

- Added `gateStage` and `gateFeedback` in `internal/orchestrate/round.go`.
- Moved `finalGate` and its three step functions (`finalVerifyStep`, `finalFixStep`, `finalReviewStep`, and `finishFinalReview`) in `internal/orchestrate/final.go` onto `runRounds`, using `final.verify`, `final.verify.max_fails`, and `highLevelIssues` in the review outcome.
- Deleted `l.budget` and `l.failsLimit` from `lane` in `internal/orchestrate/lane.go`.
- Added table tests `TestGateStageEntry` and `TestGateFeedbackClearsAfterFixTurn` in `internal/orchestrate/round_test.go`.
- Updated `docs/concepts/orchestrated-runs.md` under "The loop" to state that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

## Deviations

### Task 4

- `finalGate`'s `work` step calls `r.save()` after `finalWorkerTurn` succeeds so the `"state"` event in the golden trace matches the pre-refactor `finalFixStep` behavior.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/round_test.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: lint 5.6s, test 51.3s, docs 1.1s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
