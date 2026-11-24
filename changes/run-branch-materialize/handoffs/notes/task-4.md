# Task 4 notes

## Done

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

- Phase 3 is the last task in the design. The run loop calls only the core; it never calls `Store.Materialize`, so the
  save still happens under `runner.mu` in `runner.save`.
- `close-step` and `land-batch` remain future callers, as the design says. `MaterializeOptions` has no `Onto` field yet.
- `materialize_internal_test.go` adds `materializeGit` and `materializeGitOutput` helpers in the `orchestrate` package;
  the external test package has its own `gitRun` and `gitOutput`.

## Commit

Route the run loop through Materialize

The run loop had its own plans, replay, and field updates, so it drifted from the one operation the CLI callers use.
Calling the shared core keeps the auto-close rollback and failed-replay guarantees in one place.
