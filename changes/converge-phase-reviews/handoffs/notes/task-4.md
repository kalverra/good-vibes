# Task 4: Apply late-round narrowing to task and phase reviews and merge lane follow-ups

## Done

- Added `Policy.splitReviewVerdicts`, which applies the shared `blocksFinding` rule to a task or phase review round and returns copies keeping only the blocking issues plus the deferred findings.
- Task and phase review callbacks now call `splitReviewOutcome`: it stores only blocking findings on `Cursor.Review.Findings`, appends deferred findings to `Cursor.FollowUps`, and returns only the blocking verdicts so `feedback.md` sends the worker after what still blocks.
- A reviewer whose every finding was deferred now reads as approved, so `tickApprovedReviews` ticks its `## Reviews` box on a deferred phase approval.
- Moved the deduplicating follow-up append into one `appendFollowUps` helper used by `GateState.deferFindings`, the lane, and `landLane`, so a landed parallel lane merges its `FollowUps` into `Run.FollowUps`.
- Added four run tests: late phase deferral with a ticked box, late correctness and uncategorized findings blocking while Tests defers out of feedback, deferral after a `max_rounds` stop and resume using cumulative `Review.Rounds`, and two parallel lanes merging their follow-ups on land.

## Deviations

- The verdict filter lives in `Policy.splitReviewVerdicts` rather than filtering `reviewOutcome.verdicts` after the fact. One pass over the verdicts splits blocking from deferred, so the saved findings, the approval decision, and `feedback.md` can never disagree about a category.
- Phase review approval relies on the existing `saveStep(StepHandoff)` after `reviewPhase` to persist the cleared `Review` and the new follow-ups. Adding a save inside the approval callback would emit an extra state event, the same reason `recordReview` leaves saving to the round loop.

## Open issues

- Close-out and summary still read only `Gate.FollowUps`; task and phase follow-ups sit on `Run.FollowUps` after landing or a sequential approval but are not rendered until task 5 wires `Run.AllFollowUps()`.
- A review that runs no verdicts (no diff, or every reviewer blocked) skips the split, matching the existing behavior where an empty verdict list approves. A later phase should decide whether that should instead keep the review open.

## Next-phase notes

- Add `Run.AllFollowUps()` that combines `r.FollowUps` and `r.Gate.FollowUps` with the shared dedupe rule, then use it in `closeout.go` and `summary.go`.
- `Cursor.FollowUps` is already cloned by `cloneLaneState` and survives `beginPhase`, so the only remaining path is rendering it.
- `appendFollowUps` is unexported in `internal/orchestrate`; `AllFollowUps` can reuse it directly.

## Commit

feat(orchestrate): defer late review findings

Task and phase reviews kept every finding open until the round budget ran out, so a late cosmetic note could block a task the final gate would already have accepted. Applying the shared late-round rule and carrying deferred findings into the run keeps reviews converging and lands those notes in the close-out.
