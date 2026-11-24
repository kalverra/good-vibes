# Phase 2: Phase 2: The landing screen and landing replay use the operation

## Done

### Task 3: Switch `landSession.sign`, `landSession.cycle`, and `replayForLanding` to `Store.Materialize` with `RemoveWorktree: true`, and delete their copies of plans, replay, and field updates. Keep every printed line, and extend the landing tests to assert the saved `BranchHead`.

- `landSession.sign`, `landSession.cycle`, and `replayForLanding` call `Store.Materialize` with
  `RemoveWorktree: true`, keeping every printed line from `Materialized.Head`, `Per`, and `Commits`.
- Deleted their own plan building, worktree removal, replay, `CommitPer` update, and save.
- Unexported the worktree guard to `removeWorktreeForReplay` now that nothing outside the module uses it.
- The landing tests assert the saved `BranchHead` equals the branch tip after sign, cycle, and the landing replay.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- `runner.materialize` in `internal/orchestrate/progress.go` still owns its plans, replay, and field updates. Phase 3
  replaces it with the core `Materialize` and keeps the run-loop save under `runner.mu`.
- Group lanes still leave commits to landing; `groupProgress.commit` stays a no-op.

## Files touched

- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/orchestrate/materialize.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 6.2s, test 1m3.1s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
