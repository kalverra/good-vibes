# Phase 2: Phase 2: Hold a hosted question and a failed pre-check

## Done

### Task 3: Hold a hosted agent's request file: add `Answered` to the runner's `Holder`, and have `takeTurn` and `takeTurns` hold a hosted request as `question` until the agent settles a new turn, reading the request path again after each answer. A headless request still stops. Update the blocker section of `docs/reference/run-state.md`.

- Added `Answered` to `harness.Holder` and the runner's `roleAdapter`: it records the question turn's counter, waits
  for a new turn (counter moved or `working`), settles it through the normal guard, and returns its transcript and usage.
- A hosted request now holds as `question` instead of stopping. `holdTurn` dispatches dialog and question holds, and
  `holdQuestion` re-reads the request path after each answer so a second question keeps the same deadline.
- `takeTurn` and `takeTurns` both use the shared dispatch. A headless request still stops at once because a headless
  adapter is not a `Holder`.
- Extracted `newHold`, `holdContext`, and `holdExpiredFrom` so both hold kinds share the deadline, run-deadline, and
  halt exits.
- Updated the blocker and holding paragraphs of the run-state reference from `internal/orchestrate/doc.go`.

### Task 4: Hold a failed `each_turn` pre-check: `checkEnvironment` saves a worker `Blocker` with the check's message and remedy and a `pre-check` hold, re-runs the checks every `implement.wait.poll` until they pass or the hold ends, and then runs the turn. Add `implement.wait.poll` to config, and update the pre-check section of `docs/concepts/orchestrated-runs.md`.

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

### Task 3

- The answered turn is not bounded by `implement.call_timeout`; the hold deadline bounds it instead. The same runner
  call also waits for the person to type an answer, so a call timeout could cut a legitimate hold short when
  `implement.wait.timeout` is longer than `implement.call_timeout`.

## Open issues

### Task 3

- The role duration recorded by `harnessCall` for an answered turn includes the time a person spent answering, because
  the holder settles and returns the new turn in one call. A long question hold will inflate that role's active time.
- The answered call opens the turn's log with truncation, so the question turn's pane transcript is replaced by the
  answer turn's. The question itself stays on the saved blocker.

### Task 4

- The saved blocker question is the full readiness report, including output and each `next:` line. Phase 4 must word the
  heading from the hold and the first failing check rather than assuming a single-line question.
- The configuration reference's pre-check section describes the fields but not the hold; the concept page carries that
  behavior for now.

## Next-phase notes

### Task 3

- Retry (Phase 3) can reuse `newHold`, `holdContext`, and `holdExpiredFrom`; `harnessCall` now takes a call function
  plus a `bounded` flag, so a retry call can keep the normal `call_timeout`.
- `canHold` no longer looks at the result; a hosted adapter holds both a dialog and a request file.
- The orchestrate `holdAdapter` test fake now has an `answered` hook and an `answerCount`.
- After editing `internal/orchestrate/doc.go`, run `good-vibes docs generate run-state`, then `rumdl check --fix` on the
  reference. Docgen must emit exactly the wrapped prose or `docs generate --check` fails.

### Task 4

- Retry can reuse `newHold` and the `waitPreCheck` pattern; `holdExpiredFrom` is not involved in the pre-check path.
- `savePreCheckHold` and `stopPreCheck` deliberately leave `Pending` alone. A worker prompt saved before a resume still
  settles exactly once after the pre-check clears.
- `WaitConfig.Poll` is read at setup and resync, with `defaultWaitPoll` as the fallback. Regenerate the config reference
  after any change to `[implement.wait]` in `defaults.toml`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/harness/harness.go`
- `internal/implement/precheck.go`
- `internal/orchestrate/blocker_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/hold_internal_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/precheck_test.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/turn.go`
- `internal/runner/hold_test.go`
- `internal/runner/runner.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 300ms, lint 9.7s, markdown 0s, test 59s, test-runs 1m17.3s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
