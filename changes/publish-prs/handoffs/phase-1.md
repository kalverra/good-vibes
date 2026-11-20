# Phase 1: Phase 1: Base branch tracking, config, and git remote helpers

## Done

### Task 1: Add `[publish]` config (`provider`, `remote`, `draft = true`, `base`) and `implement.final.land = "pr"` to `internal/config/config.go` and `internal/config/defaults.toml`, with validation and config tests.

The worker wrote no notes.

### Task 2: Record `BaseBranch` at run start (`internal/orchestrate/run.go`), add `BaseBranch`, `PublishedHead`, and `PR *PRState` to `orchestrate.Run` (`internal/orchestrate/state.go`), and add `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (with `--force-with-lease`) to `internal/gitx/remote.go` with bare-repo unit tests.

- Added `BaseBranch`, `PublishedHead`, and `PR *PRState` (with `PRState`) to `orchestrate.Run` in `internal/orchestrate/state.go`, with round-trip assertions in `internal/orchestrate/state_test.go`.
- Recorded `BaseBranch` from `repo.CurrentBranch()` at run start in `internal/orchestrate/run.go` (preserving any pre-set `BaseBranch` and leaving detached `HEAD` empty), with `TestRunRecordsBaseBranch` in `internal/orchestrate/run_test.go`.
- Added `RemoteBranchSHA`, `DefaultBranch`, and `PushBranch` (supporting `--force-with-lease`) to `internal/gitx/remote.go`, with bare-repo unit tests in `internal/gitx/remote_test.go`.

## Deviations

### Task 2

- `DefaultBranch` falls back to `git ls-remote --symref <remote> HEAD` before falling back to `"main"` when `refs/remotes/<remote>/HEAD` is unset, instead of shelling out to `gh` from `internal/gitx`, keeping `gitx` purely git-based.

## Open issues

None.

## Next-phase notes

### Task 2

- `internal/publish` can now read `run.BaseBranch`, `run.PublishedHead`, and `run.PR`, and call `Repo.RemoteBranchSHA`, `Repo.DefaultBranch`, and `Repo.PushBranch` directly.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/remote.go`
- `internal/gitx/remote_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 10.3s, test 1m30.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
