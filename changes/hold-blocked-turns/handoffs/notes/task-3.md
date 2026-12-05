# Task 3: Hold a hosted agent's request file

## Done

- Added `Answered` to `harness.Holder` and the runner's `roleAdapter`: it records the question turn's counter, waits
  for a new turn (counter moved or `working`), settles it through the normal guard, and returns its transcript and usage.
- A hosted request now holds as `question` instead of stopping. `holdTurn` dispatches dialog and question holds, and
  `holdQuestion` re-reads the request path after each answer so a second question keeps the same deadline.
- `takeTurn` and `takeTurns` both use the shared dispatch. A headless request still stops at once because a headless
  adapter is not a `Holder`.
- Extracted `newHold`, `holdContext`, and `holdExpiredFrom` so both hold kinds share the deadline, run-deadline, and
  halt exits.
- Updated the blocker and holding paragraphs of the run-state reference from `internal/orchestrate/doc.go`.

## Deviations

- The answered turn is not bounded by `implement.call_timeout`; the hold deadline bounds it instead. The same runner
  call also waits for the person to type an answer, so a call timeout could cut a legitimate hold short when
  `implement.wait.timeout` is longer than `implement.call_timeout`.

## Open issues

- The role duration recorded by `harnessCall` for an answered turn includes the time a person spent answering, because
  the holder settles and returns the new turn in one call. A long question hold will inflate that role's active time.
- The answered call opens the turn's log with truncation, so the question turn's pane transcript is replaced by the
  answer turn's. The question itself stays on the saved blocker.

## Next-phase notes

- Retry (Phase 3) can reuse `newHold`, `holdContext`, and `holdExpiredFrom`; `harnessCall` now takes a call function
  plus a `bounded` flag, so a retry call can keep the normal `call_timeout`.
- `canHold` no longer looks at the result; a hosted adapter holds both a dialog and a request file.
- The orchestrate `holdAdapter` test fake now has an `answered` hook and an `answerCount`.
- After editing `internal/orchestrate/doc.go`, run `good-vibes docs generate run-state`, then `rumdl check --fix` on the
  reference. Docgen must emit exactly the wrapped prose or `docs generate --check` fails.

## Commit

feat(orchestrate): hold hosted question turns

A hosted agent that writes a request file is idle in its pane, so stopping the run forced a person to resume even
though the question could be answered in place. The lane now waits for the answer as a `question` hold and reads the
request path again, while a headless request still stops.
