# Task 2 note: cap total prose words

## Done

- Added `MaxProseWords` to `config.HighLevelDoc` with a doc comment, and `validateHighLevelDocs` now rejects a negative
  value as `docs.high_level.<name>.max_prose_words must not be negative`.
- The high-level lint pass sums `ProseSection.Words` from one `ProseSections` call and adds one `prose` finding,
  `doc has N prose words, max M`, when the total exceeds the cap. `0` turns it off.
- Added `max_prose_words` to every live high-level table (architecture 700, glossary and readme 0) and the commented
  example, added its `docgen:keys` row, reworded the `max_prose_lines` row, and described both caps in the comment above
  the tables and the high-level config text.
- Updated the `prose` entry in `docs.LintRules`, the high-level text in `internal/docs/docgen.go`, and
  `docs/concepts/living-docs.md`, then regenerated `docs/reference/config.md` and `docs/reference/doc-front-matter.md`.
- Tests: 701 words reports both numbers, 700 passes, and `0` is off; config load reads the key and rejects a negative
  value; defaults assert architecture 700 and glossary and readme 0.

## Deviations

- The task did not name `docs/concepts/living-docs.md`, but it said the architecture doc caps "the prose lines per
  section". I added the whole-doc word cap so the concept doc matches the rule.
- The design table has the commented example at `max_prose_lines = 12`. Task 2 only adds the key, so the example stays at
  its existing 10 until Phase 2 lowers the live table and the example together.

## Open issues

- This repo's `ARCHITECTURE.md` is 907 words, so `good-vibes docs lint` warns `prose: doc has 907 prose words, max 700`
  at the existing-doc level. Phase 2's "confirm this repo's ARCHITECTURE.md passes" needs the trim change (which sets 10
  lines and cuts the doc) or a raised word cap; it cannot pass on the current file.
- `good-vibes fix --fast` skips generation. The references were regenerated with `good-vibes docs generate`, and
  `gv-fix` also re-wraps `docs/reference/doc-front-matter.md`; Phase 2 must regenerate again after editing
  `defaults.toml`.
- Phase 2 still owns the live architecture `max_prose_lines = 12` (currently 25), the comment above it, the commented
  example's 12, and the template guidance.

## Next-phase notes

- Phase 2 changes defaults and template text only. The word cap is wired through config, lint, the rule text, and the
  generated references, so no further plumbing is needed.
- The two caps share the `prose` rule name, and a doc over both gets two findings: one per heading, one for the total.

## Commit

feat(docs): cap high-level docs by prose words

A per-heading line cap still lets many short sections add up to an essay. A
whole-doc word budget catches that without counting diagrams, and it reports
under the existing prose rule because both findings are fixed the same way.
