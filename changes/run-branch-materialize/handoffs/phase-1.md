# Phase 1: Phase 1: One replay operation, and commit and sign keep their history across a resume

## Done

### Task 1: Add `Materialize`, `Store.Materialize`, `MaterializeOptions`, `Materialized`, and `Replayer` in `internal/orchestrate`, with the worktree guard moved in from `cli`. Switch `replayRun` (`commit`, `sign`) to `Store.Materialize`. Land the resume test that fails on today's code (stopped run, replay with a new grouping, resume, the replayed commit survives) with the module's table tests and a CLI test that the saved `BranchHead` matches the branch tip.

- Added `Materialize`, `Store.Materialize`, `MaterializeOptions`, `Materialized`, and `Replayer` in
  `internal/orchestrate/materialize.go`. The core groups, replays, and sets `CommitPer` and `BranchHead` without
  saving; the store method guards and removes the worktree, replays, and saves.
- Moved the worktree guard out of `internal/cli/commit.go`.
- Switched `replayRun` (`commit`, `sign`) to `Store.Materialize`, so a stopped-run replay saves the branch tip a
  resume resets to.
- Added the resume regression test, the unsigned real-commit variant, the module table and store tests, and a CLI
  assertion that the saved `BranchHead` matches `git rev-parse`.

### Task 2: Docs: say in `docs/reference/commands.md` (`commit`, `sign`) that a replay of a stopped run survives a resume, and add `Materialize` to `GLOSSARY.md` as the one operation that writes a run's checkpoints to its branch. Keep `docs/concepts/orchestrated-runs.md` within its line budget.

- `docs/reference/commands.md` says a `commit` or `sign` replay of a stopped run keeps its worktree and saves the new
  branch tip, so the replay survives a resume instead of the branch rewinding.
- `GLOSSARY.md` defines `Materialize` as the one operation that writes a run's checkpoints to its branch, naming its
  callers.
- `docs/concepts/orchestrated-runs.md` names the saved tip a resume starts from and drops a handoff paragraph that
  repeated the usage text, leaving it at 1219 written lines under the 1220 budget.

## Deviations

### Task 1

- The design's operation list did not name a separate guard export. Landing still needs the guard until Phase 2
  switches it to `Store.Materialize`, so the guard lives in the module as
  `orchestrate.RemoveWorktreeForReplay` and `land.go` calls it. Phase 2 should delete that export once landing uses
  the operation.

## Open issues

### Task 1

- `runner.materialize` in `internal/orchestrate/progress.go` still owns its own plans, replay, and field updates.
  Phase 3 replaces it with the core `Materialize`.
- `landSession.sign`, `landSession.cycle`, and `replayForLanding` still own their plans, replay, and saves. Phase 2
  switches them to `Store.Materialize`.

## Next-phase notes

### Task 1

- Phase 2 can keep every printed line from `Materialized.Head`, `Per`, and `Commits`. After the switch, remove
  `RemoveWorktreeForReplay`'s export so the module's surface stays the five operations the design names.
- The regression tests are `TestCommittedReplaySurvivesResume` and
  `TestReplayedGroupingSurvivesResumeForRealCommits` in `internal/orchestrate/materialize_resume_test.go`.

### Task 2

- Phase 2 and Phase 3 change callers but not the user-facing command behavior, so these docs should still hold. Re-run
  `good-vibes docs lint` after edits to the concept doc, which sits one line under its budget.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `internal/cli/land.go`
- `internal/orchestrate/materialize.go`
- `internal/orchestrate/materialize_resume_test.go`
- `internal/orchestrate/materialize_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: docs 600ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
