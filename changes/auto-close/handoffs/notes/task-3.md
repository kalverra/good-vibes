## Done

- Implemented `runner.autoClose` in `internal/orchestrate/autoclose.go` and initialized `Run.Close` (`ClosePending`) in `resolveCloseout` when both `closeout.enabled` and `closeout.auto_close` are true.
- Wired `runner.complete` in `internal/orchestrate/run.go` to capture `done/total` task counts before calling `autoClose` and pass them to `finish(done, total)`, and skipped change-folder validation in `setup`/`loop`/`complete` when resuming an already `CloseDone` run.
- Added `CloseLine` rendering and `rewriteRunFolderSummary` in `internal/orchestrate/summary.go` so `.good-vibes/runs/<id>/summary.md` reflects the final close status even after `changes/<slug>/` is deleted.
- Added `internal/orchestrate/autoclose_test.go` covering happy path, project-name docs index header, soft-skip/fail/index-error rollback, real-commit mode, and resume idempotency; updated existing `closeout_test.go` assertions that inspect `changes/<slug>/` post-run to set `AutoClose = false`.

## Deviations

- Stage all worktree files via `r.worktree.Tree()` inside `rollbackAutoClose` before calling `ResetToTree(preTree)`, because `git read-tree --reset -u` does not delete untracked files created by `plan.Apply()` (such as the partial ADR).
- Handled `CloseDone` in `runner.setup`, `runner.loop`, and `runner.complete` so resuming a run that stopped after `autoClose` does not fail trying to validate a deleted `changes/<slug>/` folder.

## Open issues

None.

## Next-phase notes

- `autoClose` records the close checkpoint with `Close: true`, `Name: "close"`, `Phase` set to the last phase, and `Task: 0` so `CommitPlans` phase-order validation passes before Task 4 adds dedicated `Checkpoint.Close` formatting and `PerPhase`/`PerSquash` handling.
