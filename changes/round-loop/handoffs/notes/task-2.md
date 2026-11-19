# Task 2

## Done

- Moved `reviewPhase` and `phaseFixTurn` onto `runRounds` in [lane.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/lane.go), entering at `stageReview` or `stageWork` based on `Cursor.PhaseReview`, running `ensurePhaseFixNote` and `checkpointPhaseFix` in `passed`, and removing the feedback file through `fileFeedback.approved()`.
- Added `persist bool` to `localStage` and optional `label string` to `fileFeedback` in [round.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/round.go).
- Added `TestRunRoundsReviewFirstEntry` and `TestPhaseReviewStageMapping` in [round_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/round_test.go).

## Deviations

- `localStage` gained `persist bool` (enabled for `reviewPhase`) so `runRounds` saves `Cursor.PhaseReview = false` on the verify-to-review transition, matching the existing `state` event and resume behavior.
- `reviewPhase`'s `onSet` sets `cur.PhaseReview = s == stageWork || s == stageVerify` instead of `s != stageReview`, so transitioning to `stageApproved` leaves `PhaseReview` false.
- `fileFeedback` gained an optional `label string` override so `reviewPhase` keeps `phaseReviewLabel(phase)` in feedback files and `EventFeedback` while `spec.label` remains `"phase N"` for `gateBudgetStop`.

## Open issues

None.

## Next-phase notes

- `localStage{persist: true}` is available if integration needs a verify-to-review save, though integration has `review: nil`.
- `fileFeedback{l: l, label: ...}` is available if another caller's `failAttempt` label differs from its `gateBudgetStop` label.
