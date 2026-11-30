# Task 1: Add turn.go and route worker attempts through it

## Done

- Added `internal/orchestrate/turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, `takeTurn`, and the
  Turn guard for the `touchWork` and `touchPath` policies.
- Moved `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` into
  `turn.go` as private lane helpers.
- `workerAttempt` now builds a `turnSpec` with `mayTouchWork()`, runs `takeTurn`, and stops only when `takeTurn` returns
  a `*turnFailure`. Its `designBefore` argument and `runWorker` are gone, and all five callers pass the shorter signature.
- Added `turn_internal_test.go` for blocked, resumed, and cleared; blocked before the prompt; failure keeping pending;
  worker ticks and commits on an ok and a blocked turn; and the path policy keeping its file on success and nothing on
  failure.
- Documented the always-on worker guard under "What the binary owns" and added **Turn guard** and **May-touch policy** to
  `GLOSSARY.md`.

## Deviations

- `afterTurn` stays in `lane.go` for `closeoutTurn`, which the next task replaces with `takeTurn` and `mayTouchPath`. The
  worker path no longer calls it. Removing it now would mean partially implementing task 2.

## Open issues

- None.

## Next-phase notes

- Replace `runCloseout`, `closeoutTurn`, `guardCloseoutTree`, and the remaining `afterTurn` use with one `takeTurn` call
  using `mayTouchPath(closeout.md)`. Keep `closeoutAttempt`'s stop-on-cancel rule and its whole-flow reset to the first
  turn's `before` tree.
- `guardPath` already restores a moved branch through `restoreHead` and keeps the configured path across a reset, so the
  close-out turn can rely on it instead of rewinding the branch by hand.
- `turnResult.before` is the worktree tree at the turn's start for both policies. The close-out flow can pass the first
  turn's `before` to its failure reset.

## Commit

Add a single Turn module for worker turns

Worker attempts now share one turn path that owns the request, session, resume marker, step save, events, blocker
outcome, and the guard that undoes TODO ticks and branch moves. Keeping the guard inside the turn makes it run on
blocked and failed turns too, so a resume never starts from a state the worker was not allowed to leave.
