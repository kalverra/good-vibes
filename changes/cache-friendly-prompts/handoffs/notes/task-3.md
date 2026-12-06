# Task 3 note

## Done

- Reordered `renderWorker` and `renderPhaseFix` so the static intro, rules, note instructions, and checks come first, then
  a `## Change` header with the slug and design path, then proposal, design, and handoff.
- Kept the per-turn parts last in both builders: TODO, earlier task notes, working set, feedback, and
  `## Current task` / `## Current fix`.
- Reordered `final-worker.md` so rules, checks, and commit-note guidance lead, followed by the change header, proposal,
  design, and phase handoffs, with the verify failures under `## Problem` and the note path last.
- Added prefix tests: consecutive worker tasks share bytes through `## Design`, and two runs with different slugs share
  the leading rules, note, and checks prefix.
- Added a final-worker ordering test and updated the phase-fix note assertion.

## Deviations

- `writePhaseFixNote` now says "Describe the final state of the phase" rather than naming the phase number, so the note
  instructions stay byte-stable across phases. `## Current fix` still names the phase. The design asked only for the
  design path to move.
- The final worker's title dropped the slug (`# Fix the final gate`); the slug now lives in `## Change` after the static
  sections. The design's final-worker bullet only required moving sections ahead of `## Problem`, but the task asked for
  static sections ahead of the change slug too.
- "The design lives at ..." moved out of `## Rules` and into `## Change`, and the task-note correction rule now refers to
  "the design" without repeating the path.

## Open issues

- `docs/decisions/orchestration/worker-task-context.md` still shows the previous prompt-order diagram. ADRs record
  history and the close-out ADR will supersede it, but a planner reading only that ADR will see the old order.
- Custom `final-worker` overrides keep every template field, but they still own their own ordering.

## Next-phase notes

- Phase 3 is the last task. The design's manual two-session cache check still needs a real run: confirm no
  `<hc from="...">` wrapper appears and that turn 1 of a later session shows `cache_read_tokens > 0`.

## Commit

refactor(prompts): reorder worker prompts static-first

Worker prompts opened with the change slug and per-task context, so provider prefix caches could not reuse the rules and
checks across tasks or changes. Leading with the static sections and moving the per-turn tail last keeps those shared
bytes stable.
