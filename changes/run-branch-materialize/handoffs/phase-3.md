# Phase 3: Phase 3: The run loop uses the operation

## Done

### Task 4: Make `runner.materialize` keep only its `implement.commit` gate and call `Materialize` on the run worktree with `Per: PerTask`. Keep the auto-close rollback and the group landing call working, with a test that a failed replay leaves `BranchHead` and `CommitPer` unchanged.

- `runner.materialize` keeps only the `implement.commit` gate and calls the core `Materialize` on the run worktree with
  `Per: PerTask` and `Sign` from the mode.
- The core still sets `CommitPer` and `BranchHead` only after the replay succeeds, so the auto-close rollback trims its
  checkpoint while the run record keeps its old head and grouping.
- The group landing call and the final-gate and summary calls go through the same `runner.materialize`, with no change
  in behavior or save timing.
- Added `TestRunnerMaterializeReplayErrorLeavesRunAlone`, which drives `runner.materialize` with a missing base and
  asserts the replay error leaves `BranchHead`, `CommitPer`, and the branch untouched.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

- Phase 3 is the last task in the design. The run loop calls only the core; it never calls `Store.Materialize`, so the
  save still happens under `runner.mu` in `runner.save`.
- `close-step` and `land-batch` remain future callers, as the design says. `MaterializeOptions` has no `Onto` field yet.
- `materialize_internal_test.go` adds `materializeGit` and `materializeGitOutput` helpers in the `orchestrate` package;
  the external test package has its own `gitRun` and `gitOutput`.

## Files touched

- `internal/orchestrate/materialize_internal_test.go`
- `internal/orchestrate/progress.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: lint 6.3s, test 1m1.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
