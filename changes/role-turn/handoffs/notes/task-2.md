# Task 2: Run the close-out turn through `takeTurn`

## Done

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

- The design said `closeoutAttempt` performs the whole-flow reset. `closeoutResult` now carries the turn's `before`, and
  `writeCloseout` resets to the first turn's value, because `closeoutAttempt` cannot know the first turn's tree. Corrected
  the sentence in `design.md`.
- Removed `afterTurn` and `restoreBranch`, which the guard in `turn.go` replaced and nothing else called.

## Open issues

- None.

## Next-phase notes

- The reviewer batch still needs `takeTurns` with `mayTouchNothing`; `turn.go` already owns the per-turn marker and guard
  machinery that batch can reuse.
- `closeoutResult.before` is the tree the turn started from. The whole-flow reset in `writeCloseout` relies on the first
  attempt returning it even when that attempt fails.

## Commit

Run the close-out turn through takeTurn

The close-out had its own runner and a second tree guard, so its blocked and failed turns behaved differently from every
other role. One Turn module now guards the file it may write, and a failed repair resets to the tree the flow started
from.
