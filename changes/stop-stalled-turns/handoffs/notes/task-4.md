# Task 4: Add the `each_turn` limits

## Done

- `validatePreChecks` rejects an enabled `each_turn` check whose explicit timeout is over `MaxEachTurnTimeout` (5s) and tells the user to move heavy work to `implement.verify`.
- `validatePreChecks` rejects an enabled `each_turn` command that repeats a command in `implement.verify` or `implement.final.verify`, comparing whitespace-collapsed commands and naming both entries. Start-only checks keep their long timeouts and gate duplicates.
- `RunPreChecks` times every configured and built-in check and calls a new `PreCheckOptions.Warn` for one slower than `SlowPreCheckThreshold` (2s), naming the check and its time. A nil `Warn` is silent.
- Wired warnings to the run's report line through `lane.checkEnvironment` and the start/resume reporter, and to a session's stdout in `runSingle`.
- Added config-load tests for the cap, both duplicate cases, start-only exemptions, and the default 5s cap, plus runner and orchestration tests for the warning.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The docs phase should describe the 5s `each_turn` cap, the verify/final-gate duplicate rejection, and the two-second warning. `docs/reference/config.md` already covers the per-turn default and where the check runs, but not the limits or warning. The start/resume warning goes through `warnPreCheck` because the runner does not exist until after the pre-check; it writes to the live observer or the plain stream.

## Commit

Cap each-turn pre-checks and warn on slow ones

A per-turn check that runs the gate's own command or takes too long turns a quick readiness probe into duplicated work. The load-time limits and the two-second warning keep that mistake visible before it slows every worker turn.
