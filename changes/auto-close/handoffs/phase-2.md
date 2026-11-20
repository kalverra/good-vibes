# Phase 2: Phase 2: Auto-close step and commit replay

## Done

### Task 3: Implement `runner.autoClose` in `internal/orchestrate/autoclose.go` and invoke it from `runner.complete` after `writeRunSummary` (capturing `done/total` task counts before removing `changes/<slug>/`, refreshing existing docs indexes with the project directory's base name, rolling back to `preTree` on error, recording the `close` checkpoint, materializing real commits, and rewriting `.good-vibes/runs/<id>/summary.md`). Include unit tests for happy path, soft-skip/fail rollback, project-name index header, real-commit mode, and resume idempotency.

- Implemented `runner.autoClose` in `internal/orchestrate/autoclose.go` and initialized `Run.Close` (`ClosePending`) in `resolveCloseout` when both `closeout.enabled` and `closeout.auto_close` are true.
- Wired `runner.complete` in `internal/orchestrate/run.go` to capture `done/total` task counts before calling `autoClose` and pass them to `finish(done, total)`, and skipped change-folder validation in `setup`/`loop`/`complete` when resuming an already `CloseDone` run.
- Added `CloseLine` rendering and `rewriteRunFolderSummary` in `internal/orchestrate/summary.go` so `.good-vibes/runs/<id>/summary.md` reflects the final close status even after `changes/<slug>/` is deleted.
- Added `internal/orchestrate/autoclose_test.go` covering happy path, project-name docs index header, soft-skip/fail/index-error rollback, real-commit mode, and resume idempotency; updated existing `closeout_test.go` assertions that inspect `changes/<slug>/` post-run to set `AutoClose = false`.

### Task 4: Teach `CommitPlans` (`internal/orchestrate/commit.go`) and `summary.go` to handle `Checkpoint.Close` (separate final commit under `PerTask` and `PerPhase` with `Change`/`ADR`/`Ticket` trailers, folded into `PerSquash`, excluded from phase checkpoint counts) with unit tests verifying pre-close trees retain `proposal.md` and `design.md`.

- Added `closeCommitMessage` and `closeADRPath` in `internal/orchestrate/commit.go` and updated `taskPlans`, `phasePlans`, and `squashPlans` to handle `Checkpoint.Close` (separate final commit with `Change`/`ADR`/`Ticket` trailers and no `Phase` trailer under `PerTask` and `PerPhase`; folded into the single commit with a `- Close: wrote <ADRPath> and removed changes/<slug>/` bullet under `PerSquash`).
- Updated `checkpointsForPhase` in `internal/orchestrate/summary.go` to skip `Checkpoint.Close` so phase checkpoint counts and checkpoint lists exclude the post-run close checkpoint.
- Added unit tests in `internal/orchestrate/commit_test.go` (`TestCommitPlansCloseCheckpoint`, `TestCommitPlansAutoClosePreCloseTreesRetainChangeFiles`) verifying commit messages, trailers, and that pre-close trees retain `proposal.md` and `design.md` while the close tree contains the ADR and removes `changes/<slug>/`.
- Added `TestBuildSummaryExcludesCloseCheckpointFromPhaseCounts` in `internal/orchestrate/summary_test.go`.

## Deviations

### Task 3

- Stage all worktree files via `r.worktree.Tree()` inside `rollbackAutoClose` before calling `ResetToTree(preTree)`, because `git read-tree --reset -u` does not delete untracked files created by `plan.Apply()` (such as the partial ADR).
- Handled `CloseDone` in `runner.setup`, `runner.loop`, and `runner.complete` so resuming a run that stopped after `autoClose` does not fail trying to validate a deleted `changes/<slug>/` folder.

## Open issues

None.

## Next-phase notes

### Task 3

- `autoClose` records the close checkpoint with `Close: true`, `Name: "close"`, `Phase` set to the last phase, and `Task: 0` so `CommitPlans` phase-order validation passes before Task 4 adds dedicated `Checkpoint.Close` formatting and `PerPhase`/`PerSquash` handling.

## Files touched

- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint reused, test reused; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 2
