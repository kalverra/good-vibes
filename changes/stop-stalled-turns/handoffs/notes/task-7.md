# Task 7: Update the orchestrated-runs doc with the per-turn check and its stop

## Done

- `docs/concepts/orchestrated-runs.md`: the Readiness checks section says a run repeats the `each_turn` checks before every worker turn from the run worktree, including the note-fix turn, and that a failure stops the run before the turn with the cursor left at the work step and the check's output and remedy.
- The loop's worker step names the repeated pre-check before the worker starts, and the Stopping and observing list adds a failed per-turn pre-check to the stop reasons.
- Raised the doc's line budget from 1270 to 1277 and named the per-turn pre-check stop in its reason.
- `good-vibes docs lint` passes.

## Deviations

None to the design.

## Open issues

None.

## Next-phase notes

The phase doc task ended the docs work for this change. `docs/concepts/orchestrated-runs.md` now sits at its 1277-line budget exactly, so a later addition there needs a trim or a renewed reason. The start/resume paragraph and the per-turn paragraph share one config reference link; keep that split if the section is rewritten.

## Commit

Document the per-turn pre-check and its stop

A run could stall when a host gate lapsed after the start checks passed. The orchestrated-runs concept doc now says where the repeated check runs and how its failure stops the run before the worker spends a turn.
