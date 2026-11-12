# Task 3: Add `## Earlier tasks in this phase` to a fresh task session's first prompt

## Done

- `change.EarlierTasksBrief` builds `## Earlier tasks in this phase` from earlier approved tasks' notes in the same
  phase, with each task line, its `Done`, and its forward sections. It skips `Docs: none` tasks, placeholder notes, and
  notes without a `Done`.
- `change.IsPlaceholderNote` and `change.PlaceholderNoteDone` give the brief and the binary's placeholder one shared
  definition; `renderPlaceholderNote` writes the constant.
- `lane.earlierTaskNotes` reads notes for the phase's checkpoints before the current task. `lane.workerTurn` appends the
  brief only when `promptDocs` reports a fresh session, so a gate or review fix round in the live session leaves it out.
- The section is capped at 6 KB (`EarlierTasksBriefLimit`): it drops the oldest tasks' `Done` bodies first, then drops
  the oldest tasks whole.
- Tests cover a fresh second task in one phase, a review fix round without the brief, `Docs: none` and placeholder
  skipping, and both stages of the cap. Docs: the first-turn document list in `docs/concepts/orchestrated-runs.md`.

## Deviations

None.

## Open issues

- The brief keeps a forward section whose body is `None.`, so a quiet earlier task adds a few lines. The cap bounds the
  size; the formatter could omit those sections if the noise ever matters.

## Next-phase notes

- The final handoff reads this note through the assembled `Done` and forward sections. The shared placeholder check stays
  beside `CheckTaskNote`, which still accepts a placeholder.
