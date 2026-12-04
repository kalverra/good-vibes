# Task 6

## Done

- `generated: true` is a front-matter field, parsed strictly like every other key.
- A generated doc gets a `generated-prose` finding when a non-blank line outside a generated region is not its H1; region
  markers and blank lines do not count.
- Generated docs skip `budget-lines`, `budget-spans`, `budget-fences`, and `budget-override` entirely.
- `Scan.Impact` keeps generated docs off the impact list; a doc with only some regions stays on it.
- `docs/reference/doc-front-matter.md` documents the field, a Whole-doc generation section, the rule, and the budget
  skip. The Generated regions section of `docs/concepts/living-docs.md` explains the flag and both skips.

## Deviations

- The design says only the H1 may sit outside a region. I also let blank lines and the region markers themselves pass,
  because a generated doc must carry markers and blank lines are not prose.
- `living-docs.md` was already at the edge of its 250 written-line budget after the Readers section and the docs-pass
  edits. I condensed the Generated regions prose to fit and dropped the sentence naming `tools/docgen` as a repo-only
  tool; the doc still names `tools/docgen` in the next paragraph.

## Open issues

- This task only adds the flag and the checks. The `generated` package still compares region bodies, and no generator
  prints front matter, an H1, or an intro yet; Phases 5 and 6 wire that.
- A `generated: true` doc with no region at all and only an H1 passes `generated-prose`, as the design specifies. Nothing
  proves the flag is honest until a drift check compares at least one region.
- High-level docs still use their own `max_prose_lines`; the budget skip only reaches configured doc types. A generated
  high-level doc would need that path handled separately.

## Next-phase notes

- Task 7 can set `generated: true` on the docs it fully generates. Lint accepts the H1 outside a region or inside one,
  and the region markers still need `docs.generated` tables.
- Keep `hand-list`, `generate_first`, `hand-reference`, and `handwritten` in Task 7; none of them are in this change.
- A generated doc keeps every other body rule: `names-path`, `hand-table`, `fence-marker`, and the fence checks still
  run, while fences and code spans inside regions are already skipped by the markdown helpers.

## Commit

feat(docs): add generated-doc lint rule

A generated reference doc should be provably generator-owned, not a hand-written doc with a region bolted on. The flag
fails hand-written prose, skips budgets, and keeps the doc off the impact list so the drift check is its only judge.
