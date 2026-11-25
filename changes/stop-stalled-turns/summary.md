---
slug: stop-stalled-turns
run: 20261125-183617-stop-stalled-turns
outcome: done
generated: 2026-11-25T19:15:17Z
---

# Run summary: stop-stalled-turns

## Outcome

- Status: done
- Branch: stop-stalled-turns
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 7
- Duration: 35m22s
- Cost: $0.58
- Fresh input tokens: 686284
- Cache read tokens: 29242816
- Cache write tokens: 0
- Output tokens: 166589

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 30095689 | $0.58 |

## Phases

### Phase 1: Order-proof failure fingerprint

Tasks:

- [x] Make `Result.Fingerprint` hash sorted, deduplicated, normalized lines per failed check and drop `(cached)` markers in `NormalizeOutput`. Add `Budgets.repeatsLast` and use it in `runRoundVerify` for the "same failure" note instead of `Repeats >= 1`. Add the glossary term `Failure fingerprint`, and update `docs/concepts/orchestrated-runs.md` where it describes the repeat stop and the feedback note.

Phase totals: 1 checkpoints, 5m47s, $0.05, 1829084 input / 21326 output / 1770562 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Make `Result.Fingerprint` hash sorted, deduplicated, normalized lines per failed check and drop `(cached)` markers in `NormalizeOutput`. Add `Budgets.repeatsLast` and use it in `runRoundVerify` for the "same failure" note instead of `Repeats >= 1`. Add the glossary term `Failure fingerprint`, and update `docs/concepts/orchestrated-runs.md` where it describes the repeat stop and the feedback note.

- `Result.Fingerprint` now hashes each failed check's normalized output as trimmed, deduplicated, sorted lines, so output order and repeated lines no longer change the hash.
- `NormalizeOutput` drops `(cached)` markers in addition to durations and `ok pkg 1.2s` timings.
- Added `Budgets.repeatsLast`, and `runRoundVerify` uses it for the "same failure" note instead of `Repeats >= 1`.
- Added the `Failure fingerprint` glossary term and updated `docs/concepts/orchestrated-runs.md` for the repeat stop and the feedback note.
- Added tests for reordered, duplicated, and cached output, for the three-reordered-failures stop, and for the honest repeat note.

### Phase 2: Stop unchanged fix turns

Tasks:

- [x] Export `gate.Snapshot` and `gate.ChangedPaths`. Add `Budgets.NoChange`, `noChangeLimit`, the unchanged-turn branch in `runRounds` that skips the gate and writes `unchanged` feedback, and the `gateBudgetStop` stop with its message. Replace the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote`. Cover the scenarios under "No-op fix turns", "One read-only turn", "First turn already complete", "Note-only turn", and "Resume". Update `docs/concepts/orchestrated-runs.md` for the new stop and `docs/reference/run-state.md` for the saved counter.

Phase totals: 1 checkpoints, 11m17s, $0.21, 12724004 input / 59852 output / 12517068 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Export `gate.Snapshot` and `gate.ChangedPaths`. Add `Budgets.NoChange`, `noChangeLimit`, the unchanged-turn branch in `runRounds` that skips the gate and writes `unchanged` feedback, and the `gateBudgetStop` stop with its message. Replace the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote`. Cover the scenarios under "No-op fix turns", "One read-only turn", "First turn already complete", "Note-only turn", and "Resume". Update `docs/concepts/orchestrated-runs.md` for the new stop and `docs/reference/run-state.md` for the saved counter.

- Exported `gate.Snapshot` and `gate.ChangedPaths` and switched the gate's own callers to them.
- Added `Budgets.NoChange` (`no_change` in state) and `noChangeLimit = 2`; `clearGateFailures` and `resetGateFailures` both zero it.
- Added the unchanged fix-turn branch through `runRoundWorkStep`: it snapshots around the work step, ignores the change folder's `handoffs/` writes, skips the gate, spends an attempt, and writes the `unchanged` feedback. A changed turn resets the counter, and `gateBudgetStop` stops at the limit with the designed message.
- Replaced the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote` (`none`, `repeated`, `unchanged`) and worded the unchanged note in `mergeFeedback`.
- Added coverage for no-op fix turns, one read-only turn, an already-complete first turn, a note-only turn, and resume. Updated the integration fixtures to write progress markers on stuck turns so the existing verify-budget tests still reach their stops. Updated both named docs.

### Phase 3: Re-check opted-in pre-checks before each worker turn

Tasks:

- [x] Add `each_turn` to `PreCheckConfig`, `PreCheckOptions.EachTurn`, and `lane.checkEnvironment`, called first in `workerAttempt` and run from the worktree. Cover the "Lapse mid-run", "Check not opted in", and "Check timeout and cancel" scenarios. Update `docs/reference/config.md`, `internal/config/defaults.toml`, and `docs/concepts/implement-sessions.md` (a session has no round loop, so `each_turn` has no effect there).
- [x] Add the `each_turn` limits to `validatePreChecks` (the 5s cap and the verify and final-gate duplicate check) and the `Warn` hook for a check slower than two seconds, wired to the run's report line and the session's output. Cover the "Config limits" and "Slow check warning" scenarios.
- [x] Docs: in `docs/reference/config.md` and the `defaults.toml` comment, replace the `lint` pre-check example (it runs `golangci-lint run ./...` with a 120s timeout, the pattern the limits forbid) with a focus-gate example and a tool-present example. Say that a pre-check reads machine state and never the project's code, that `each_turn` checks are capped at 5s and may not repeat a verify command, and that any check over two seconds prints a warning.
- [x] Amend `ARCHITECTURE.md`: in the orchestration paragraph under "Entry and flow", say `orchestrate` repeats opted-in pre-checks before each worker turn. Amend `GLOSSARY.md`: change the Pre-check definition so it runs before `implement` starts an agent, and again before each worker turn when its config sets `each_turn`. Run `good-vibes docs lint`.
- [x] Docs: update `docs/concepts/orchestrated-runs.md` with the per-turn check and its stop.

Phase totals: 5 checkpoints, 17m22s, $0.30, 15041959 input / 78559 output / 14647046 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5, task-6, task-7 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `each_turn` to `PreCheckConfig`, `PreCheckOptions.EachTurn`, and `lane.checkEnvironment`, called first in `workerAttempt` and run from the worktree. Cover the "Lapse mid-run", "Check not opted in", and "Check timeout and cancel" scenarios. Update `docs/reference/config.md`, `internal/config/defaults.toml`, and `docs/concepts/implement-sessions.md` (a session has no round loop, so `each_turn` has no effect there).

- Added `each_turn` to `PreCheckConfig` and `PreCheckOptions.EachTurn`. When `EachTurn` is set, `RunPreChecks` runs only enabled checks that opted in; start and resume still run every enabled check.
- Added `MaxEachTurnTimeout` (5s) and made an `each_turn` check with no explicit timeout use it. The cap validation and slow-check warning remain for the next task.
- Added `lane.checkEnvironment`, called first in `workerAttempt`. It runs the per-turn set from the lane's worktree, stops with the check report on failure, and stops with `stopReason(ctx)` when the context is canceled.
- Covered lapse mid-run, a check without `each_turn`, timeout, cancellation, and the runner's own start-versus-per-turn selection.
- Updated `docs/reference/config.md`, `internal/config/defaults.toml`, and `docs/concepts/implement-sessions.md`; regenerated the config key table.

### Task 4: Add the `each_turn` limits to `validatePreChecks` (the 5s cap and the verify and final-gate duplicate check) and the `Warn` hook for a check slower than two seconds, wired to the run's report line and the session's output. Cover the "Config limits" and "Slow check warning" scenarios.

- `validatePreChecks` rejects an enabled `each_turn` check whose explicit timeout is over `MaxEachTurnTimeout` (5s) and tells the user to move heavy work to `implement.verify`.
- `validatePreChecks` rejects an enabled `each_turn` command that repeats a command in `implement.verify` or `implement.final.verify`, comparing whitespace-collapsed commands and naming both entries. Start-only checks keep their long timeouts and gate duplicates.
- `RunPreChecks` times every configured and built-in check and calls a new `PreCheckOptions.Warn` for one slower than `SlowPreCheckThreshold` (2s), naming the check and its time. A nil `Warn` is silent.
- Wired warnings to the run's report line through `lane.checkEnvironment` and the start/resume reporter, and to a session's stdout in `runSingle`.
- Added config-load tests for the cap, both duplicate cases, start-only exemptions, and the default 5s cap, plus runner and orchestration tests for the warning.

### Task 5: Docs: in `docs/reference/config.md` and the `defaults.toml` comment, replace the `lint` pre-check example (it runs `golangci-lint run ./...` with a 120s timeout, the pattern the limits forbid) with a focus-gate example and a tool-present example. Say that a pre-check reads machine state and never the project's code, that `each_turn` checks are capped at 5s and may not repeat a verify command, and that any check over two seconds prints a warning.

- Replaced the `lint` pre-check example in `docs/reference/config.md` with a focus-gate check (opted into `each_turn`) and a tool-present check.
- Replaced the same example in the `defaults.toml` comment and renamed the disabled-override example to match.
- Documented that a pre-check reads machine state and never the project's code, that `each_turn` checks are capped at 5s and may not repeat a verify or final-gate command, and that any check over two seconds prints a warning.

### Task 6: Amend `ARCHITECTURE.md`: in the orchestration paragraph under "Entry and flow", say `orchestrate` repeats opted-in pre-checks before each worker turn. Amend `GLOSSARY.md`: change the Pre-check definition so it runs before `implement` starts an agent, and again before each worker turn when its config sets `each_turn`. Run `good-vibes docs lint`.

- `ARCHITECTURE.md`: the orchestration paragraph under "Entry and flow" now says `orchestrate` repeats the pre-checks opted into `each_turn` before each worker turn.
- `GLOSSARY.md`: the Pre-check definition runs before `implement` starts an agent and again before each worker turn when its config sets `each_turn`.
- `good-vibes docs lint` passes.

### Task 7: Docs: update `docs/concepts/orchestrated-runs.md` with the per-turn check and its stop.

- `docs/concepts/orchestrated-runs.md`: the Readiness checks section says a run repeats the `each_turn` checks before every worker turn from the run worktree, including the note-fix turn, and that a failure stops the run before the turn with the cursor left at the work step and the check's output and remedy.
- The loop's worker step names the repeated pre-check before the worker starts, and the Stopping and observing list adds a failed per-turn pre-check to the stop reasons.
- Raised the doc's line budget from 1270 to 1277 and named the per-turn pre-check stop in its reason.
- `good-vibes docs lint` passes.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/reference/commands.md — still true: it says a start and a resume run every enabled pre-check from the project root, and that is unchanged. The per-turn pass is an extra, opt-in run from the worktree, and the section already links to `config.md#pre-checks` for the fields, which now cover `each_turn`. (claude@claude-sonnet-5-5)
