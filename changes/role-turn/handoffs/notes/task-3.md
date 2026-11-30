## Done

- Added `takeTurns` with one worktree snapshot, one `mayTouchNothing` guard per batch, the shared step saved once
  before the goroutines, and markers and sessions settled in index order.
- `runReviewers` now builds `turnSpec`s, calls `takeTurns`, and only archives verdict and prompt files, parses
  verdicts, and sends done events.
- Removed `checkReviewTree` and the hand-taken `preTree` from `review`, `reviewHandoff`, and `finalReview`. Folded the
  private `turn` struct and `reviewerTurn` onto `turnSpec`.
- Added tests for a reviewer edit that is reset and stops, an edit plus a block, a three-reviewer batch with one
  blocked reviewer, and the save-once order. The batch tests pass under `go test -race`.
- Updated the reviewer paragraph under "What the binary owns" and the final-gate reviewer sentence in
  `docs/concepts/orchestrated-runs.md`.

## Deviations

- `turnResult` gained an `err` field, because one batch can have several failed turns and `takeTurns` returns a single
  batch error. `runReviewers` words each failure as `reviewer N`. Corrected the struct and the `takeTurns` comment in
  `design.md`.
- Session values settle inside `takeTurns`, but `runReviewers` still emits the session display event after each
  `review-done` event. That keeps the round-trace event order unchanged while the marker and session writes stay in
  the batch.

## Open issues

- A batch with both a failure and a block still does not save the blocked reviewer's marker, matching the old path.
  The failure stop wins, as it did before.

## Next-phase notes

- `endPhase` and `runner.beginPhase` still write `Pending` and `Blocker` by hand. The turn helpers in `turn.go` now own
  every other marker write, so those two are the remaining sites to fold onto the marker reset.
- `takeTurns` reports failed turns in each `turnResult.err`; a later caller that wants a different stop policy can
  inspect them without changing the batch.

## Commit

Fold reviewer batches onto takeTurns

Reviewers now share one snapshot, one guard, and one step save per batch, so a reviewer edit is reset even when another reviewer blocks. Moving the guard out of the review callers leaves the read-only rule in one place.
