# Phase 2: Phase 2: Reviewer batches and the last marker writes

## Done

### Task 3: Add `takeTurns` with one snapshot and one `mayTouchNothing` guard per batch, the step saved once before the goroutines, and markers and sessions settled in index order. Make `runReviewers` build specs, call `takeTurns`, and only archive and parse verdicts and send done events. Remove `checkReviewTree` and the hand-taken `preTree` in `review`, `reviewHandoff`, `finalReview`, and `reaskDocVerdicts`, and fold `turn` and `reviewerTurn` in `session.go` onto `turnSpec`. Test a reviewer edit reset and stopped, an edit plus a block, a batch with one blocked reviewer, and the save-once order under `-race`. Docs: the reviewer paragraph under "What the binary owns" and the final-gate reviewer sentence in `docs/concepts/orchestrated-runs.md` say the reset runs after every reviewer batch, blocked or not.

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

### Task 4: Route the last marker writes through `turn.go`: `endPhase`'s legacy worker branch calls `abandonTurn`, and `runner.beginPhase` calls the marker reset. Test the legacy handoff resume and the close-out exception, and check the "Pending and blocker" section of `docs/reference/run-state.md` still matches the rules, rewriting any sentence that no longer does.

- `endPhase`'s legacy handoff branch now calls `l.abandonTurn("worker")`, which drops a stale worker pending marker,
  its blocker, and its open window unless the step is `close-out`.
- `runner.beginPhase` calls `l.resetMarkers()` on the run lane instead of writing `Pending` and `Blocker` itself.
- Added tests for the legacy handoff marker reset, the close-out exception that keeps both markers, and the phase
  boundary reset.
- Extended the "Pending and blocker" section of `docs/reference/run-state.md` with the phase-boundary reset and the
  close-out exception.

## Deviations

### Task 3

- `turnResult` gained an `err` field, because one batch can have several failed turns and `takeTurns` returns a single
  batch error. `runReviewers` words each failure as `reviewer N`. Corrected the struct and the `takeTurns` comment in
  `design.md`.
- Session values settle inside `takeTurns`, but `runReviewers` still emits the session display event after each
  `review-done` event. That keeps the round-trace event order unchanged while the marker and session writes stay in
  the batch.

## Open issues

### Task 3

- A batch with both a failure and a block still does not save the blocked reviewer's marker, matching the old path.
  The failure stop wins, as it did before.

## Next-phase notes

### Task 3

- `endPhase` and `runner.beginPhase` still write `Pending` and `Blocker` by hand. The turn helpers in `turn.go` now own
  every other marker write, so those two are the remaining sites to fold onto the marker reset.
- `takeTurns` reports failed turns in each `turnResult.err`; a later caller that wants a different stop policy can
  inspect them without changing the batch.

### Task 4

- Phase 2 is the last phase in the design. The only remaining `.Pending` and `.Blocker` writes sit in `turn.go`,
  `state.go`, and the status read models that clone a blocker for display.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/run-state.md`
- `internal/orchestrate/blocker_internal_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/turn.go`
- `internal/orchestrate/turn_internal_test.go`
- `internal/orchestrate/usage_result_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 7.8s, markdown 100ms, test 1m11.5s, tidy 0s, docs 1.2s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
