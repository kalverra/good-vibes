# Task 3: Phase 3: Re-check opted-in pre-checks before each worker turn

## Done

- Added `each_turn` to `PreCheckConfig` and `PreCheckOptions.EachTurn`. When `EachTurn` is set, `RunPreChecks` runs only enabled checks that opted in; start and resume still run every enabled check.
- Added `MaxEachTurnTimeout` (5s) and made an `each_turn` check with no explicit timeout use it. The cap validation and slow-check warning remain for the next task.
- Added `lane.checkEnvironment`, called first in `workerAttempt`. It runs the per-turn set from the lane's worktree, stops with the check report on failure, and stops with `stopReason(ctx)` when the context is canceled.
- Covered lapse mid-run, a check without `each_turn`, timeout, cancellation, and the runner's own start-versus-per-turn selection.
- Updated `docs/reference/config.md`, `internal/config/defaults.toml`, and `docs/concepts/implement-sessions.md`; regenerated the config key table.

## Deviations

None to the approach. Corrected the design's context bullet that said pre-checks run only at start and resume, since an opted-in check now also runs before each worker turn.

## Open issues

None.

## Next-phase notes

The next task adds the load-time limits: reject an `each_turn` timeout above 5s, reject an `each_turn` command that equals a verify or final-gate command, and add the over-two-second `Warn` hook to `RunPreChecks`. The 5s default timeout and `each_turn` filtering already live in the runner, so that task should extend `validatePreChecks` and thread `Options.PreCheckExec`'s caller through `Warn` rather than reshape the per-turn call.

## Commit

Re-check per-turn pre-checks before a worker turn

A host gate can close mid-run after the start pass, leaving the worker to spend turns against a machine that can no longer make progress. Running the opted-in checks before each turn stops the run with the gate's own output and remedy, while the cursor stays on the work stage so a resume reruns the same turn.
