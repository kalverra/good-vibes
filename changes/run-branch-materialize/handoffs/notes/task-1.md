# Task 1 notes

## Done

- Added `Materialize`, `Store.Materialize`, `MaterializeOptions`, `Materialized`, and `Replayer` in
  `internal/orchestrate/materialize.go`. The core groups, replays, and sets `CommitPer` and `BranchHead` without
  saving; the store method guards and removes the worktree, replays, and saves.
- Moved the worktree guard out of `internal/cli/commit.go`.
- Switched `replayRun` (`commit`, `sign`) to `Store.Materialize`, so a stopped-run replay saves the branch tip a
  resume resets to.
- Added the resume regression test, the unsigned real-commit variant, the module table and store tests, and a CLI
  assertion that the saved `BranchHead` matches `git rev-parse`.

## Deviations

- The design's operation list did not name a separate guard export. Landing still needs the guard until Phase 2
  switches it to `Store.Materialize`, so the guard lives in the module as
  `orchestrate.RemoveWorktreeForReplay` and `land.go` calls it. Phase 2 should delete that export once landing uses
  the operation.

## Open issues

- `runner.materialize` in `internal/orchestrate/progress.go` still owns its own plans, replay, and field updates.
  Phase 3 replaces it with the core `Materialize`.
- `landSession.sign`, `landSession.cycle`, and `replayForLanding` still own their plans, replay, and saves. Phase 2
  switches them to `Store.Materialize`.

## Next-phase notes

- Phase 2 can keep every printed line from `Materialized.Head`, `Per`, and `Commits`. After the switch, remove
  `RemoveWorktreeForReplay`'s export so the module's surface stays the five operations the design names.
- The regression tests are `TestCommittedReplaySurvivesResume` and
  `TestReplayedGroupingSurvivesResumeForRealCommits` in `internal/orchestrate/materialize_resume_test.go`.

## Commit

Materialize run branches through one operation

commit and sign replayed the branch but left BranchHead stale, so the next resume rewound the branch and lost the
replay. Putting the guard, grouping, replay, and saved head in one operation makes every caller record the tip it
wrote.
