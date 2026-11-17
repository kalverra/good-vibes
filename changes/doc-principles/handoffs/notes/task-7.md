# Task 7 handoff

## Done

- Added `markdown.Tables`, which returns each pipe table's header line and body first-column cells, skipping fences, HTML comments, generated regions, and indented code.
- Added the `hand-table` rule to `Scan.Lint`: three or more body rows, every first cell exactly one code span, and every span owned by the same vocabulary pattern in `compileVocabs` order. Docs under `docs.names.exclude` are skipped.
- Compiled vocabularies once per `Lint` call and passed the rules into `lintDoc`, so the rule reads patterns and never runs a list command.
- Documented the rule in the Generated regions section of `docs/concepts/living-docs.md` and in the lint rules list of `docs/reference/doc-front-matter.md`.
- Added parser and rule tests, including the floor, mixed vocabularies, prose cells, generated and fenced tables, exclusions, file-line numbers, and first-pattern-wins order.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- The current repo has no hand-written table that trips the rule, so `docs lint --all` stays green. Phase 5's budget defaults do not affect it.
- `markdown.Tables` treats a table as a header row plus a delimiter row and keeps every following line with a pipe until a blank line. A later table rule can reuse `Table.First`; the three-row floor lives in `docs`, not `markdown`.
- A broken vocabulary pattern still owns nothing for `hand-table` (the rule skips nil regexps), while `names-<vocab>` already reports the broken pattern.
