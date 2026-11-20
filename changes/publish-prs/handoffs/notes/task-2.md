# Task 2

## Done

- Added `BaseBranch`, `PublishedHead`, and `PR *PRState` (with `PRState`) to `orchestrate.Run` in `internal/orchestrate/state.go`, with round-trip assertions in `internal/orchestrate/state_test.go`.
- Recorded `BaseBranch` from `repo.CurrentBranch()` at run start in `internal/orchestrate/run.go` (preserving any pre-set `BaseBranch` and leaving detached `HEAD` empty), with `TestRunRecordsBaseBranch` in `internal/orchestrate/run_test.go`.
- Added `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (supporting `--force-with-lease`) to `internal/gitx/remote.go`, with bare-repo unit tests in `internal/gitx/remote_test.go`.

## Deviations

- `DefaultBranch` falls back to `git ls-remote --symref <remote> HEAD` before falling back to `"main"` when `refs/remotes/<remote>/HEAD` is unset, instead of shelling out to `gh` from `internal/gitx`, keeping `gitx` purely git-based.

## Open issues

None.

## Next-phase notes

- `internal/publish` can now read `run.BaseBranch`, `run.PublishedHead`, and `run.PR`, and call `Repo.RemoteBranchSHA`, `Repo.DefaultBranch`, and `Repo.PushBranch` directly.

## Commit

Track base branch and add git remote helpers

Publishing finished runs as pull requests—and stacking dependent PRs—needs each run to remember the branch it started from and the last commit it pushed. Adding remote inspection and lease-guarded push helpers to gitx gives the upcoming publish package safe primitives without shelling out to gh for git operations.
