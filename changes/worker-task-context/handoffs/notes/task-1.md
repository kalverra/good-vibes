# Task 1: Fixed parts first, with the full TODO

## Done

- Fresh worker prompts lead with the sections fixed for the run or lane and end with `## Current task`, which names the task and its note path.
- `## TODO` lists every phase, marks the current task with `>`, keeps later tasks as context, and shows sibling phases as off-limits headings. Fix rounds omit it because their session already holds the plan.
- The checks re-run rule now opens the feedback section for task, gate-fix, phase-fix, final, and integration prompts, so the checks section is byte-stable across attempts.
- `TrimDesign`'s comment, the prompt tests, a new prefix test, and the worker-prompt parts of `docs/concepts/orchestrated-runs.md` all match the new order.

## Deviations

- The task named task and final workers for the re-run rule move. Removing `failed` from `checksSection` also took the rule from the phase-fix and integration prompts, so their feedback and verify-problem blocks now carry it instead of losing it.

## Open issues

None.

## Next-phase notes

- Add `## Working set` between earlier task notes and feedback, and load it only when `promptDocs.Fresh`, the same gate the TODO uses.
- `docs/concepts/orchestrated-runs.md` is at its 1295-line concept budget after this edit. Phase 2's working-set prose must replace existing lines or add a budget override with a reason.

## Commit

Put fixed worker prompt sections first

Fresh task sessions now share a byte-equal prefix, so a provider's cache can serve the rules, checks, and design across tasks. The TODO and current task moved last so the worker sees the plan and ends on the one task to implement.
