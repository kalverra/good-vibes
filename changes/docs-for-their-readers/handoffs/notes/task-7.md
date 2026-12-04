# Task 7

## Done

- `hand-list` flags a bullet list of three or more names from one vocabulary, sharing `hand-table`'s patterns and
  exclusions. Markdown gained `BulletLists`, and `Tables` and `BulletLists` now share one visible-line mask.
- `generate_first` is a doc-type key, `true` on `reference` in the embedded defaults. A doc of that type with no
  generated region and no `generated: true` gets a `hand-reference` warning at `warn` level, even when the doc changed.
- A `handwritten` front-matter reason clears `hand-reference`; a reason the doc no longer needs once it has a region is
  reported as `handwritten`.
- The `reference.md` starter carries a generated-region placeholder and a comment that names the generate-first rule.
- `docs/reference/config.md` has the generated `generate_first` key row, and `docs/reference/doc-front-matter.md`
  documents the field, the key, and the `hand-list`, `hand-reference`, and `handwritten` rules.

## Deviations

- `hand-list` requires every item to be exactly one code span, mirroring `hand-table`'s every-cell rule, rather than
  counting a subset of three names in a larger list.
- `handwritten` is a plain string; a blank or whitespace-only reason counts as absent and leaves `hand-reference` in
  place.
- The starter's placeholder is a real region marker with no `docs.generated` table. `docs lint` passes as the design's
  verification asks, but `check` will ask the repo to register a generator before that placeholder region checks clean.
- The config reference had no room for the new prose under its line budget, so only the generated key row landed there;
  the rule explanation lives in `doc-front-matter.md`.

## Open issues

- This repo's `change-files`, `doc-front-matter`, and `run-state` references now warn `hand-reference`; Phases 5 and 6
  wire their generators.
- `docs template reference` output has an unregistered region until its user adds a `docs.generated.<name>` table, so
  `check` fails until then even though lint passes.
- `hand-list` groups adjacent bullet lines only. A loose list with blank lines between items becomes several short
  lists, so three names split that way do not trigger.

## Next-phase notes

- Phase 5 and 6 generators should set `generated: true` and register `docs.generated` tables. The starter's placeholder
  region is named `reference`.
- Task 8's `configure` work can offer a generator for each `hand-reference` finding and explain `handwritten` for docs
  with no source of truth.
- `hand-table` and `hand-list` share `namesVocab`; reuse it if another list shape needs the same vocabulary test.

## Commit

feat(docs): add generate-first lint rules

Reference docs are the easiest place for hand-written facts to drift from code, so the docs tree now nudges every repo
to generate them. The warning, its `handwritten` escape, and the new list rule make the gap visible without failing an
adopting repo on day one.
