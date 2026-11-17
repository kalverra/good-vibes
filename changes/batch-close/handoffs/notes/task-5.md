# Task 5: Docs: describe the draft turn and its keys

## Done

- Added `## Close-out draft` to `docs/concepts/orchestrated-runs.md`, covering when the turn runs, the worker fallback,
  the prompt inputs, the `draft: true` marker and `done` refusal, the tree guard, folding into the last checkpoint,
  soft failure and repair, blocked turns, resume states, and where the spend lands.
- Added the `Close-out` line to the Run summary section and named the draft spend in the Totals bullet; `status` now
  mentions the close-out state.
- Added `### Close-out draft` to `docs/reference/config.md` with the `implement.closeout.*` and
  `implement.prompts.closeout` keys, defaults, template fields, and failure behavior, linked to the concept section.

## Deviations

- `docs/reference/config.md` was already 13 written lines over its 760-line budget after the new section, so its
  `budget.max_lines` rose to 800 and the reason now names the close-out draft keys. The doc still has no second home for
  the key tables, so splitting it would break the anchors the reason protects.

## Open issues

- `docs/concepts/change-lifecycle.md` still describes `done`'s close-out refusal without the draft marker, as task 4's
  note recorded. This task named only the config reference and orchestrated-runs concept, so it left that doc alone.
- No test reads this prose; only `good-vibes docs lint` checks it. The close-out behavior is pinned by the orchestrate
  and CLI tests from tasks 2–4.

## Next-phase notes

- Phase 3 changes the landing hint in `landSession.printDone` and the close skill. The close-out concept section now
  explains the marker and `done` refusal, but it does not describe the landing hint; update `docs/reference/commands.md`
  or `docs/concepts/orchestrated-runs.md` if the hint wording lands there.
- The new concept section is the place to link a future close-out detail, such as a status or dashboard field, so the
  config reference stays a table of keys.
- The close skill's text must still contain `change.CloseoutGuide` verbatim; this task changed no skill or golden.
