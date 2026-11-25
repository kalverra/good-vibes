# Task 3: base sync before the final gate

## Done

- Added `gitx.Fetch`, `gitx.CommitTree`, and `gitx.UpdateRef`, and made `MergeTrees` write zdiff3 conflict markers.
- Added the `sync` gate stage before `verify`, `GateStageSync`, and `Run.Sync`; `beginFinalGate` now saves `sync` and a
  resume re-enters it.
- Added `Store.RebaseCheckpoints`, which three-way merges every checkpoint tree onto the new base and writes new hidden
  refs; a real-commit run then replays the rebased checkpoints from the moved `Run.Base`.
- The sync target is the local base branch tip, or the fetched remote-tracking tip for a `pr` recipe. A failed fetch
  warns and keeps the local ref.
- Added tests for fetch, zdiff3 markers, checkpoint rebasing, a clean run sync, and the unchanged-base no-op, and
  documented the base, sync stage, and saved fields in `docs/reference/run-state.md`.

## Deviations

- `Store.RebaseCheckpoints` takes the repo and run as well as `old` and `target`. It needs `MergeTrees` and the hidden
  refs to do the work the design names, and the design listed only the revisions.
- Clean rebased checkpoints are written as commits chained from the new tip. The branch still replays their trees
  linearly, and the hidden refs stay inspectable.
- A conflict writes the conflicted tree, saves the folded checkpoint names, and stops. The integration round that
  resolves it and saves the sync checkpoint is the next task.
- A run with no final verify and no final reviewers creates no gate, so it has no sync stage. That is the existing
  final-gate behavior, not a new omission.

## Open issues

- `Run.Sync` does not save the conflict paths yet, only the folds. The next task should add them or carry them on the
  sync checkpoint so the integration prompt can name the files.
- `syncTarget` fetches only for a `pr` recipe. A `merge` recipe uses the local base ref, as designed.
- `RebaseCheckpoints` rewrites the run's sequential checkpoints only. Group lane checkpoints stay private and are never
  replayed, so they are left alone.

## Next-phase notes

- `runRounds` has a `syncStage` hook that only the final gate sets. A conflict stop leaves `Gate.Stage = sync`, so a
  resume re-enters the same stage.
- `RebaseOutcome` already returns the rebased prefix, `Folded`, and `Conflicts`; use it for the sync checkpoint and
  `Run.Sync.Resolved`.
- `MergeTrees` now always writes zdiff3 markers, so lane integration prompts see the ancestor's lines too.
- `Store.RebaseCheckpoints` moves no ref when any checkpoint conflicts, so the old refs stay available for inspection
  until the integration round saves its result.

## Commit

Add base sync before the final gate

A run can finish while its base branch moves underneath it, and the old checkpoint trees would revert those changes.
Merging the run tree and every checkpoint onto the base tip keeps the branch linear and makes final verify and review
judge the tree that will ship.
