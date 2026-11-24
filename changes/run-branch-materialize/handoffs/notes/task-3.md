# Task 3 notes

## Done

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

- `runner.materialize` in `internal/orchestrate/progress.go` still owns its plans, replay, and field updates. Phase 3
  replaces it with the core `Materialize` and keeps the run-loop save under `runner.mu`.
- Group lanes still leave commits to landing; `groupProgress.commit` stays a no-op.

## Commit

Save BranchHead when landing replays a run

The landing screen and `pr` replay wrote the branch but left BranchHead stale, so a later resume could reset the branch
and drop the replay. Sending them through Store.Materialize records the tip they wrote.
