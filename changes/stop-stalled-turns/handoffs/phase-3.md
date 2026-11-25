# Phase 3: Phase 3: Re-check opted-in pre-checks before each worker turn

## Done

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

## Deviations

### Task 3

None to the approach. Corrected the design's context bullet that said pre-checks run only at start and resume, since an opted-in check now also runs before each worker turn.

### Task 7

None to the design.

## Open issues

None.

## Next-phase notes

### Task 3

The next task adds the load-time limits: reject an `each_turn` timeout above 5s, reject an `each_turn` command that equals a verify or final-gate command, and add the over-two-second `Warn` hook to `RunPreChecks`. The 5s default timeout and `each_turn` filtering already live in the runner, so that task should extend `validatePreChecks` and thread `Options.PreCheckExec`'s caller through `Warn` rather than reshape the per-turn call.

### Task 4

The docs phase should describe the 5s `each_turn` cap, the verify/final-gate duplicate rejection, and the two-second warning. `docs/reference/config.md` already covers the per-turn default and where the check runs, but not the limits or warning. The start/resume warning goes through `warnPreCheck` because the runner does not exist until after the pre-check; it writes to the live observer or the plain stream.

### Task 5

`docs/reference/config.md` is back at its 900-line budget exactly, so the next addition there needs a trim or a renewed budget reason.

### Task 6

`ARCHITECTURE.md` and `GLOSSARY.md` are high-level docs and guarded; both are inside the change's `amends` list, so the edit is expected. `docs/reference/config.md` already carries the field detail, so the high-level docs only restate the timing and rely on that reference.

### Task 7

The phase doc task ended the docs work for this change. `docs/concepts/orchestrated-runs.md` now sits at its 1277-line budget exactly, so a later addition there needs a trim or a renewed reason. The start/resume paragraph and the per-turn paragraph share one config reference link; keep that split if the section is rewritten.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/implement.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/implement/precheck.go`
- `internal/implement/precheck_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/precheck_test.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5, task-6, task-7
- Verify: verify passed: docs 700ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
