# Task 5

## Done

- Extended `gitx.Repo.InspectLanding` (`internal/gitx/land.go`) with `cleanChange bool` so dirty/untracked main-tree files under `changes/<slug>/` are classified against `run.ChangeCopy` even when neither `HEAD` nor the run branch contains `changes/<slug>/`, preserving `StaleChange` recovery for hand-edited files while marking clean copies as `SafeBackups`.
- Updated `internal/cli/land.go` and `internal/cli/commit.go` for auto-closed runs: prune empty `changes/<slug>/` directories after moving backups to `main-backup/`, print `closed: <ADRPath>` instead of `next: good-vibes done <slug>`, and run `cleanupRun` after merge or checkout (leaving checkpoint refs intact on `keep`).
- Updated `internal/cli/change_cmds.go` to render `orchestrate.CloseLine(run)` in `good-vibes status <slug>` and keep `Done` auto-closed runs visible in `currentRun`.
- Added `gitx` (`TestInspectLandingCleanChangeClassifiesUntrackedChangeFiles`) and CLI (`TestApplyLandAutoClosedMergesAndCleansUp`, `TestApplyLandAutoClosedCheckoutCleansUpRefs`, `TestApplyLandScreenAutoClosedStaleChangeAndKeep`, `TestStatusShowsCloseState`) tests.

## Deviations

- Updated `currentRun` in `internal/cli/change_cmds.go` to retain `Done` runs with `CloseDone`, because auto-close deletes `changes/<slug>/` from the run worktree so `view.InRun` is `false` even before landing.

## Open issues

None.

## Next-phase notes

None.

## Commit

Handle auto-closed runs during landing and status

Auto-closed runs remove `changes/<slug>/` from the worktree and commit the ADR on the run branch, so landing needs to clean up untracked main-tree copies without losing hand-edited files or leaving stale checkpoint refs behind. Exposing `CloseLine` in `status` and keeping `Done` auto-closed runs visible lets users inspect the close outcome before landing.
