---
slug: run-branch-materialize
run: 20261124-005557-run-branch-materialize
outcome: done
generated: 2026-11-24T01:14:22Z
---

# Run summary: run-branch-materialize

## Outcome

- Status: done
- Branch: run-branch-materialize
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 3
- Checkpoints: 4
- Duration: 15m59s
- Cost: $0.25
- Fresh input tokens: 404192
- Cache read tokens: 9092150
- Cache write tokens: 0
- Output tokens: 64685

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 9561027 | $0.25 |

## Phases

### Phase 1: One replay operation, and commit and sign keep their history across a resume

Tasks:

- [x] Add `Materialize`, `Store.Materialize`, `MaterializeOptions`, `Materialized`, and `Replayer` in `internal/orchestrate`, with the worktree guard moved in from `cli`. Switch `replayRun` (`commit`, `sign`) to `Store.Materialize`. Land the resume test that fails on today's code (stopped run, replay with a new grouping, resume, the replayed commit survives) with the module's table tests and a CLI test that the saved `BranchHead` matches the branch tip.
- [x] Docs: say in `docs/reference/commands.md` (`commit`, `sign`) that a replay of a stopped run survives a resume, and add `Materialize` to `GLOSSARY.md` as the one operation that writes a run's checkpoints to its branch. Keep `docs/concepts/orchestrated-runs.md` within its line budget.

Phase totals: 2 checkpoints, 8m3s, $0.16, 6793904 input / 39627 output / 6560044 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: The landing screen and landing replay use the operation

Tasks:

- [x] Switch `landSession.sign`, `landSession.cycle`, and `replayForLanding` to `Store.Materialize` with `RemoveWorktree: true`, and delete their copies of plans, replay, and field updates. Keep every printed line, and extend the landing tests to assert the saved `BranchHead`.

Phase totals: 1 checkpoints, 3m29s, $0.04, 1061546 input / 9478 output / 998480 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Switch `landSession.sign`, `landSession.cycle`, and `replayForLanding` to `Store.Materialize` with `RemoveWorktree: true`, and delete their copies of plans, replay, and field updates. Keep every printed line, and extend the landing tests to assert the saved `BranchHead`.

- `landSession.sign`, `landSession.cycle`, and `replayForLanding` call `Store.Materialize` with
  `RemoveWorktree: true`, keeping every printed line from `Materialized.Head`, `Per`, and `Commits`.
- Deleted their own plan building, worktree removal, replay, `CommitPer` update, and save.
- Unexported the worktree guard to `removeWorktreeForReplay` now that nothing outside the module uses it.
- The landing tests assert the saved `BranchHead` equals the branch tip after sign, cycle, and the landing replay.

### Phase 3: The run loop uses the operation

Tasks:

- [x] Make `runner.materialize` keep only its `implement.commit` gate and call `Materialize` on the run worktree with `Per: PerTask`. Keep the auto-close rollback and the group landing call working, with a test that a failed replay leaves `BranchHead` and `CommitPer` unchanged.

Phase totals: 1 checkpoints, 3m30s, $0.04, 1347991 input / 10052 output / 1272346 cache read / 0 cache write tokens

Checkpoints: task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Make `runner.materialize` keep only its `implement.commit` gate and call `Materialize` on the run worktree with `Per: PerTask`. Keep the auto-close rollback and the group landing call working, with a test that a failed replay leaves `BranchHead` and `CommitPer` unchanged.

- `runner.materialize` keeps only the `implement.commit` gate and calls the core `Materialize` on the run worktree with
  `Per: PerTask` and `Sign` from the mode.
- The core still sets `CommitPer` and `BranchHead` only after the replay succeeds, so the auto-close rollback trims its
  checkpoint while the run record keeps its old head and grouping.
- The group landing call and the final-gate and summary calls go through the same `runner.materialize`, with no change
  in behavior or save timing.
- Added `TestRunnerMaterializeReplayErrorLeavesRunAlone`, which drives `runner.materialize` with a missing base and
  asserts the replay error leaves `BranchHead`, `CommitPer`, and the branch untouched.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none
