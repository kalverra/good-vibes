# Task 4: Route a sync conflict through the integration round

## Done

- Moved the lane-free round out of `integrateGroup` into `integrateTree(scope)`; a lane landing and a base sync now share it.
- A sync conflict writes the conflicted tree, saves `Run.Sync.Problem`, and runs an integration round whose prompt names the base branch, the old and new tips, and the conflicted files.
- An approved round rebases the clean checkpoint prefix, folds the rest into one `sync` checkpoint, moves `Run.Base`, records `Run.Sync.Folded` and `Run.Sync.Resolved`, and replays a real-commit branch.
- The final reviewers' verify summary appends `; base sync resolved: <files>`.
- Amended the Integration term and added Base sync in `GLOSSARY.md`, the Git and worktree safety section in `ARCHITECTURE.md`, and the final gate and integration sections of `docs/concepts/orchestrated-runs.md`; corrected the sync table in `docs/reference/run-state.md`.

## Deviations

- Added `Problem` to `SyncState`, which the design's flowchart used but its struct list omitted. It is how a resume finds and continues a stopped sync integration.
- A checkpoint rebase conflict whose run tree merged cleanly folds into the `sync` checkpoint without a worker turn, because the head tree already holds the right result.
- The sync round spends the final gate's budgets and clears them before verify, so the sync problem gets its own budget and the gate starts fresh.
- `newBudgets` lost its unused parameter to clear a `unparam` lint finding.

## Open issues

- `saveSyncCheckpoint` always names the checkpoint `sync`. A second sync, such as the ship-time resync planned for phase 4, would append a checkpoint with the same name and ref. Phase 4 should choose a unique name or reuse the existing checkpoint.
- The final reviewer template hides the verify summary when no final verify commands are configured, so a sync resolved in a review-only gate has no place to name its files in that line.

## Next-phase notes

- `syncBase` resumes a saved conflict by itself, so `orchestrate.Resync` can reuse the same path and only has to set its stage and reopen the worktree.
- `finishSync` resets `Gate.Round` and `Gate.Budgets`; a resumed sync still gets a fresh budget from `Start`.
- `Run.Sync.From`, `To`, `Folded`, and `Resolved` are ready for the ship report and `summary.md`.
- The sync integration verifies changes since the new base tip, so the base's own changes are not re-checked.

## Commit

Route sync conflicts through integration

A moved base that conflicts now gets one integration turn instead of a stop, and the conflicting checkpoints fold into a single sync checkpoint. The final reviewers see the sync and its resolved files in the verify summary.
