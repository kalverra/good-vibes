# Task 10 notes

## Done

- Added `## Principles` to `docs/concepts/living-docs.md` near the top: one intro paragraph, a five-row table with
  "Principle", "Code checks", and "You judge" columns, and a closing paragraph pointing a doc that trips a check at
  either making it true or adding a `budget` override with a reason.
- Added the same five principles to the `docs` skill as a `## Principles` section with one numbered item each, naming
  the findings that check it (`budget-lines`, `budget-spans`, `hand-table`, `budget-fences`, `names-path`,
  `names-<vocab>`, `summary`) and what to do about each.
- Reworded the skill's concept-diagram rule to name the findings: a missing Overview is a `section` finding, and an
  Overview with no Mermaid fence is a `diagram` finding.
- Kept `.agents/skills/docs/SKILL.md`, `internal/templates/files/skills/docs/SKILL.md`, and
  `internal/templates/testdata/golden/skills/docs/SKILL.md` byte-identical.
- `good-vibes docs lint`, `go test ./internal/templates/ ./internal/docs/ ./internal/markdown/`, and `docs index` pass.

## Deviations

- The design's table says principle 4 checks "generated drift"; it appears once in principle 2 and once in principle 4,
  matching the design. The judge column is shortened to "Does the prose match the code?" to stay under the 120-column
  Markdown limit. No behavior changes.
- The skill names `names-<vocab>` for the vocabulary findings rather than "vocab names", so a reader can grep the rule.

## Open issues

- None.

## Next-phase notes

- The concept type has no `diagram_sections` yet, so the skill's reworded concept-diagram rule describes the defaults
  the next task sets, not current behavior. Task 11 must add `diagram_sections = ["Overview"]` on `concept` and an
  Overview diagram to every concept doc, including `living-docs`.
- The new section moved `living-docs` from 103 to 120 written lines and added eight code spans; it stays well under the
  planned 250-line and 60-span concept budgets.
- `docs index` was rerun; it made no change, because titles and summaries did not move.
