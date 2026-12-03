# Task 1 notes

## Done

- `harness.Request` now carries `TurnFiles` with a done path and block request path, and `callHarness` names
  `<run folder>/turns/<turn>.done` beside `blockers/<turn>.json` without touching the done file.
- The desktop runner clears the done file and appends the done instructions before a prompt. A resume records the
  turn's files without clearing them or sending the prompt again.
- The settle guard is replaced by one `turnEnd` loop that settles on the done file after one confirming poll, on the
  block request, or at once when Herdr reports blocked. Process diffing, quiet windows, the background limit, and the
  per-harness `TurnEnder` readers are gone.
- Runner tests cover the confirming poll, a wake after the file, block requests, blocked status, fallback without
  registration, context cancellation, stale-file clearing, resume, and the multiplexer. Orchestration tests cover the
  named turn files per turn, reviewer, and lane, the headless prompt, and the turn guard ignoring the done file for
  reviewers and close-outs.
- `GLOSSARY.md` gains **Done file**, and the turn-end text in `docs/guides/herdr.md`,
  `docs/concepts/orchestrated-runs.md`, and `docs/reference/run-state.md` describes the new contract.

## Deviations

None.

## Open issues

- Nudges, `errNoDoneFile`, and the nudge-cap failure are not implemented yet; the loop waits for the done file until
  the call deadline. Task 2 owns them.
- `good-vibes docs area sync` moved two pre-existing mis-filed ADRs to clear a docs lint failure on the base:
  `adr-area-folders.md` to `docs/decisions/docs/`, and `decision-areas.md` to `docs/decisions/docs/replaced/`. The
  change itself does not alter either ADR.
- Live Herdr checks were not run; task 3 owns the isolated-core checks.

## Next-phase notes

- Add `NudgeAfter`, `MaxNudges`, `errNoDoneFile`, and the warning path inside `turnEnd.settle`. The idle clock starts
  when the loop first sees idle with neither file, and resets whenever `get` or `waitTurn` reports work or a moved
  turn.
- Task 3 still owns removing `claudeSelfWakeTools` and `Request.Hosted`; `docs/concepts/orchestrated-runs.md` keeps one
  sentence naming the self-wake tools for that task to drop.

## Commit

End hosted turns on a done file

Hosted turns now finish only when the agent writes the turn's done file, or its block request, with one confirming poll catching an agent that wakes again. This replaces process diffing, quiet windows, and per-harness turn-end readers with one file contract the lane names beside the block request.
