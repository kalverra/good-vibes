# Phase 2: Phase 2: Base sync before the final gate

## Done

### Task 3: Add the `sync` gate stage with the clean path: `gitx.Fetch`, zdiff3 markers in `MergeTrees`, `Store.RebaseCheckpoints`, `Run.Sync`, and the moved `Run.Base`; update `docs/reference/run-state.md`.

- Added `gitx.Fetch`, `gitx.CommitTree`, and `gitx.UpdateRef`, and made `MergeTrees` write zdiff3 conflict markers.
- Added the `sync` gate stage before `verify`, `GateStageSync`, and `Run.Sync`; `beginFinalGate` now saves `sync` and a
  resume re-enters it.
- Added `Store.RebaseCheckpoints`, which three-way merges every checkpoint tree onto the new base and writes new hidden
  refs; a real-commit run then replays the rebased checkpoints from the moved `Run.Base`.
- The sync target is the local base branch tip, or the fetched remote-tracking tip for a `pr` recipe. A failed fetch
  warns and keeps the local ref.
- Added tests for fetch, zdiff3 markers, checkpoint rebasing, a clean run sync, and the unchanged-base no-op, and
  documented the base, sync stage, and saved fields in `docs/reference/run-state.md`.

### Task 4: Extract `integrateTree(scope)` from `integrateGroup`, add the prompt's sync block, and route a sync conflict through it with the fold into a `sync` checkpoint and the resolved files in the final verify summary. Amend the **Integration** term in `GLOSSARY.md` to cover base sync, add **Base sync**, and amend the Git and worktree safety section of `ARCHITECTURE.md`. Update the final gate and integration sections of `docs/concepts/orchestrated-runs.md`.

- Moved the lane-free round out of `integrateGroup` into `integrateTree(scope)`; a lane landing and a base sync now share it.
- A sync conflict writes the conflicted tree, saves `Run.Sync.Problem`, and runs an integration round whose prompt names the base branch, the old and new tips, and the conflicted files.
- An approved round rebases the clean checkpoint prefix, folds the rest into one `sync` checkpoint, moves `Run.Base`, records `Run.Sync.Folded` and `Run.Sync.Resolved`, and replays a real-commit branch.
- The final reviewers' verify summary appends `; base sync resolved: <files>`.
- Amended the Integration term and added Base sync in `GLOSSARY.md`, the Git and worktree safety section in `ARCHITECTURE.md`, and the final gate and integration sections of `docs/concepts/orchestrated-runs.md`; corrected the sync table in `docs/reference/run-state.md`.

## Deviations

### Task 3

- `Store.RebaseCheckpoints` takes the repo and run as well as `old` and `target`. It needs `MergeTrees` and the hidden
  refs to do the work the design names, and the design listed only the revisions.
- Clean rebased checkpoints are written as commits chained from the new tip. The branch still replays their trees
  linearly, and the hidden refs stay inspectable.
- A conflict writes the conflicted tree, saves the folded checkpoint names, and stops. The integration round that
  resolves it and saves the sync checkpoint is the next task.
- A run with no final verify and no final reviewers creates no gate, so it has no sync stage. That is the existing
  final-gate behavior, not a new omission.

### Task 4

- Added `Problem` to `SyncState`, which the design's flowchart used but its struct list omitted. It is how a resume finds and continues a stopped sync integration.
- A checkpoint rebase conflict whose run tree merged cleanly folds into the `sync` checkpoint without a worker turn, because the head tree already holds the right result.
- The sync round spends the final gate's budgets and clears them before verify, so the sync problem gets its own budget and the gate starts fresh.
- `newBudgets` lost its unused parameter to clear a `unparam` lint finding.

## Open issues

### Task 3

- `Run.Sync` does not save the conflict paths yet, only the folds. The next task should add them or carry them on the
  sync checkpoint so the integration prompt can name the files.
- `syncTarget` fetches only for a `pr` recipe. A `merge` recipe uses the local base ref, as designed.
- `RebaseCheckpoints` rewrites the run's sequential checkpoints only. Group lane checkpoints stay private and are never
  replayed, so they are left alone.

### Task 4

- `saveSyncCheckpoint` always names the checkpoint `sync`. A second sync, such as the ship-time resync planned for phase 4, would append a checkpoint with the same name and ref. Phase 4 should choose a unique name or reuse the existing checkpoint.
- The final reviewer template hides the verify summary when no final verify commands are configured, so a sync resolved in a review-only gate has no place to name its files in that line.

## Next-phase notes

### Task 3

- `runRounds` has a `syncStage` hook that only the final gate sets. A conflict stop leaves `Gate.Stage = sync`, so a
  resume re-enters the same stage.
- `RebaseOutcome` already returns the rebased prefix, `Folded`, and `Conflicts`; use it for the sync checkpoint and
  `Run.Sync.Resolved`.
- `MergeTrees` now always writes zdiff3 markers, so lane integration prompts see the ancestor's lines too.
- `Store.RebaseCheckpoints` moves no ref when any checkpoint conflicts, so the old refs stay available for inspection
  until the integration round saves its result.

### Task 4

- `syncBase` resumes a saved conflict by itself, so `orchestrate.Resync` can reuse the same path and only has to set its stage and reopen the worktree.
- `finishSync` resets `Gate.Round` and `Gate.Budgets`; a resumed sync still gets a fresh budget from `Start`.
- `Run.Sync.From`, `To`, `Folded`, and `Resolved` are ready for the ship report and `summary.md`.
- The sync integration verifies changes since the new base tip, so the base's own changes are not re-checked.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/run-state.md`
- `internal/gitx/commit.go`
- `internal/gitx/merge.go`
- `internal/gitx/merge_test.go`
- `internal/gitx/remote.go`
- `internal/gitx/remote_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/integration.md`
- `internal/orchestrate/round.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/sync.go`
- `internal/orchestrate/sync_test.go`
- `internal/orchestrate/testdata/round_trace/final_gate_verify_fix_review_approve.json`
- `internal/orchestrate/testdata/round_trace/parallel_group_verify_fail.json`
- `internal/runview/runview.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 7.6s, test 1m11.1s, docs 1.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
