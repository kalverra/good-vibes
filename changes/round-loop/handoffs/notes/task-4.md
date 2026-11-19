## Done

- Added `gateStage` and `gateFeedback` in `internal/orchestrate/round.go`.
- Moved `finalGate` and its three step functions (`finalVerifyStep`, `finalFixStep`, `finalReviewStep`, and `finishFinalReview`) in `internal/orchestrate/final.go` onto `runRounds`, using `final.verify`, `final.verify.max_fails`, and `highLevelIssues` in the review outcome.
- Deleted `l.budget` and `l.failsLimit` from `lane` in `internal/orchestrate/lane.go`.
- Added table tests `TestGateStageEntry` and `TestGateFeedbackClearsAfterFixTurn` in `internal/orchestrate/round_test.go`.
- Updated `docs/concepts/orchestrated-runs.md` under "The loop" to state that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

## Deviations

- `finalGate`'s `work` step calls `r.save()` after `finalWorkerTurn` succeeds so the `"state"` event in the golden trace matches the pre-refactor `finalFixStep` behavior.

## Open issues

None.

## Next-phase notes

None.
