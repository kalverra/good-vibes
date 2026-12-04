# Task 3 note

## Done

- `snapshotTurn` writes the worktree tree only for `touchPath` and `touchNothing`; a `touchWork` guard now reads just the head and the design text.
- `turnResult.before` and `turnGuard.before` are documented as set for path turns and reviewer batches only.
- `TestTakeTurnWorkerPolicy` asserts the worker turn reports no `before`, and `TestTakeTurnPathPolicy` pins that a path turn still reports one. Tick and commit reversion coverage is unchanged.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The gate snapshot and change-copy work in the next task is independent of this change. Closeout already uses a path turn, so its `firstBefore` reset still sees a tree.

## Commit

perf(orchestrate): skip the worker's pre-turn tree

A worker turn never reads the tree it snapshots, so writing it cost two git processes per turn for nothing. Only path turns and reviewer batches compare trees now.
