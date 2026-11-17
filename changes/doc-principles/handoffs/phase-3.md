# Phase 3: Phase 3: Tables that should be generated

## Done

### Task 7: Add `markdown.Tables` and the `hand-table` rule in `Scan.Lint`, using `compileVocabs` order, a three-row floor, and `docs.names.exclude`; describe it in `docs/concepts/living-docs.md` and the lint rules list in `docs/reference/doc-front-matter.md`

- Added `markdown.Tables`, which returns each pipe table's header line and body first-column cells, skipping fences, HTML comments, generated regions, and indented code.
- Added the `hand-table` rule to `Scan.Lint`: three or more body rows, every first cell exactly one code span, and every span owned by the same vocabulary pattern in `compileVocabs` order. Docs under `docs.names.exclude` are skipped.
- Compiled vocabularies once per `Lint` call and passed the rules into `lintDoc`, so the rule reads patterns and never runs a list command.
- Documented the rule in the Generated regions section of `docs/concepts/living-docs.md` and in the lint rules list of `docs/reference/doc-front-matter.md`.
- Added parser and rule tests, including the floor, mixed vocabularies, prose cells, generated and fenced tables, exclusions, file-line numbers, and first-pattern-wins order.

## Deviations

None.

## Open issues

### Task 7

- None.

## Next-phase notes

### Task 7

- The current repo has no hand-written table that trips the rule, so `docs lint --all` stays green. Phase 5's budget defaults do not affect it.
- `markdown.Tables` treats a table as a header row plus a delimiter row and keeps every following line with a pipe until a blank line. A later table rule can reuse `Table.First`; the three-row floor lives in `docs`, not `markdown`.
- A broken vocabulary pattern still owns nothing for `hand-table` (the rule skips nil regexps), while `names-<vocab>` already reports the broken pattern.

## Files touched

- `docs/concepts/living-docs.md`
- `docs/reference/doc-front-matter.md`
- `internal/docs/docs_test.go`
- `internal/docs/handtable.go`
- `internal/docs/lint.go`
- `internal/markdown/tables.go`
- `internal/markdown/tables_test.go`

## Run log

- Mode: 
- Checkpoints: task-7
- Verify: verify passed: lint 5.9s, test 47.2s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
