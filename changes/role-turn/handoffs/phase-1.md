# Phase 1: Phase 1: One Turn module for single turns

## Done

### Task 1: Add `turn.go` with `mayTouch`, `turnSpec`, `turnResult`, `turnFailure`, and `takeTurn`, owning the request, session, `ResumePending`, step save, events, blocker outcome, and the Turn guard for the work and path policies. Move `resumePending`, `clearBlocked`, `clearBlocker`, `stopBlocked`, `revertAgentTicks`, and `restoreBranch` in as private helpers. Make `workerAttempt` call `takeTurn` with `mayTouchWork`, drop its `designBefore` argument and `runWorker` and `afterTurn`, and update its five callers. Add `turn_internal_test.go` covering blocked, resumed, cleared; blocked before the prompt; failure keeping pending; and the worker policy on an ok and a blocked turn. Docs: in `docs/concepts/orchestrated-runs.md`, say under "What the binary owns" that the binary undoes ticks and branch moves after every worker turn, blocked or not. Add **Turn guard** and **May-touch policy** to `GLOSSARY.md` after **Turn**.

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

### Task 2: Make the close-out turn one `takeTurn` call with `mayTouchPath(closeout.md)`: remove `runCloseout`, `closeoutTurn`, and `guardCloseoutTree`, keep the stop-on-cancel rule in `closeoutAttempt`, and reset to the first turn's `before` tree when the close-out fails. Test a stray file kept out and a failed close-out leaving the tree clean, and keep `closeout_test.go` passing. Docs: the close-out paragraph in `docs/concepts/orchestrated-runs.md` names the path policy and that it also holds on a blocked turn.

- The close-out now runs one `takeTurn` call with `mayTouchPath(closeout.md)`, so the path policy guards its file and
  resets every other edit on success, block, and failure.
- Removed `runCloseout`, `closeoutTurn`, and `guardCloseoutTree`, along with the now-dead `afterTurn` and
  `restoreBranch` helpers.
- `closeoutAttempt` keeps the stop-on-cancel rule: a canceled turn saves its spend and stops, while any other failed
  turn is a soft close-out failure.
- A failed close-out, including a failed repair after a partial first file, resets to the first turn's `before` tree.
- Added coverage for a blocked path-policy turn keeping its file and dropping a stray one, and for a failed close-out
  repair leaving the tree clean. Updated the existing stray-file test for the Turn guard's warning text.
- The close-out paragraph in `docs/concepts/orchestrated-runs.md` names the `mayTouchPath(closeout.md)` policy and says
  the guard also runs on a blocked turn.

## Deviations

### Task 1

- `afterTurn` stays in `lane.go` for `closeoutTurn`, which the next task replaces with `takeTurn` and `mayTouchPath`. The
  worker path no longer calls it. Removing it now would mean partially implementing task 2.

### Task 2

- The design said `closeoutAttempt` performs the whole-flow reset. `closeoutResult` now carries the turn's `before`, and
  `writeCloseout` resets to the first turn's value, because `closeoutAttempt` cannot know the first turn's tree. Corrected
  the sentence in `design.md`.
- Removed `afterTurn` and `restoreBranch`, which the guard in `turn.go` replaced and nothing else called.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- Replace `runCloseout`, `closeoutTurn`, `guardCloseoutTree`, and the remaining `afterTurn` use with one `takeTurn` call
  using `mayTouchPath(closeout.md)`. Keep `closeoutAttempt`'s stop-on-cancel rule and its whole-flow reset to the first
  turn's `before` tree.
- `guardPath` already restores a moved branch through `restoreHead` and keeps the configured path across a reset, so the
  close-out turn can rely on it instead of rewinding the branch by hand.
- `turnResult.before` is the worktree tree at the turn's start for both policies. The close-out flow can pass the first
  turn's `before` to its failure reset.

### Task 2

- The reviewer batch still needs `takeTurns` with `mayTouchNothing`; `turn.go` already owns the per-turn marker and guard
  machinery that batch can reuse.
- `closeoutResult.before` is the tree the turn started from. The whole-flow reset in `writeCloseout` relies on the first
  attempt returning it even when that attempt fails.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/turn.go`
- `internal/orchestrate/turn_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.2s, markdown 100ms, test 1m11.7s, tidy 0s, docs 1.1s; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
