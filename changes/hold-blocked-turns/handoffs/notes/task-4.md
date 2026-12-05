## Done

- `checkEnvironment` now saves a `worker` blocker with the readiness report and its configured remedy, plus a
  `pre-check` hold, and re-runs the `each_turn` checks every `implement.wait.poll` until they pass or the hold ends.
- A passing check clears the blocker and hold without touching `pending`; an expired or canceled hold stops with the
  saved blocker and the readiness report as its reason.
- Added `implement.wait.poll` (default `30s`) to config, defaults, duration validation, `config show --origin`, and the
  generated configuration reference.
- `implement.RunPreChecks` now returns a `*PreCheckError` with each `PreCheckFailure`, so the lane can save every
  failure's remedy instead of parsing the printed report.
- Updated the pre-check and stopping prose in `docs/concepts/orchestrated-runs.md`, the generated run-state reference,
  and added tests for a passing hold, a repeated failure that keeps the first deadline, and a deadline stop.

## Deviations

None.

## Open issues

- The saved blocker question is the full readiness report, including output and each `next:` line. Phase 4 must word the
  heading from the hold and the first failing check rather than assuming a single-line question.
- The configuration reference's pre-check section describes the fields but not the hold; the concept page carries that
  behavior for now.

## Next-phase notes

- Retry can reuse `newHold` and the `waitPreCheck` pattern; `holdExpiredFrom` is not involved in the pre-check path.
- `savePreCheckHold` and `stopPreCheck` deliberately leave `Pending` alone. A worker prompt saved before a resume still
  settles exactly once after the pre-check clears.
- `WaitConfig.Poll` is read at setup and resync, with `defaultWaitPoll` as the fallback. Regenerate the config reference
  after any change to `[implement.wait]` in `defaults.toml`.

## Commit

feat(orchestrate): hold failed pre-checks

A failed per-turn readiness check used to stop the run even when the condition was temporary. Holding the turn and
rechecking lets a person clear the gate without losing the run or making them resume by hand.
