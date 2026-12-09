# Task 2 notes

## Done

- Added `Scan.lintEntriesUnused`: for every doc whose high-level config has `guard = "entries"`, it builds one use text
  from the visible prose of non-ADR, non-generated docs and matches each term case-insensitively with hyphen/space and
  plural tolerance, then counts anchor links from any doc. It warns once per unused term on the entries doc and skips
  when that doc's lint level is `off`.
- Added `markdown.VisibleText`, which reuses `visibleLines` to strip HTML comments, fenced code, generated regions, and
  indented code while keeping inline code spans.
- Registered `entries-unused` in `docs.LintRules` and regenerated `docs/reference/doc-front-matter.md`, including a
  sentence in the generated entries prose that points a code-only term at a code comment.
- Added matcher, use-text, anchor-link, severity, dedupe, file-guard, and pre-trim real-world tests. The pre-trim fixture
  is `internal/docs/testdata/glossary-pretrim/glossary.txt` plus `use.txt`, and the test asserts exactly the twelve terms
  that trim-high-level-docs cut.

## Deviations

- Masking lives in `markdown.VisibleText` rather than a second walk in `internal/docs`, so a generated region or fence is
  read one way across the package.
- The pre-trim fixture is plain `.txt`. `gv-fix` hands rumdl explicit paths, so `.markdownlintignore` cannot keep a
  fixture `.md` out of the fixer; a non-Markdown suffix keeps the snapshots as test input only.
- `use.txt` holds 60 visible lines taken from this repo's living docs plus one sentence for each retained term those docs
  no longer name (the same terms Phase 3 must name). Without those sentences the fixture would flag 25 terms, not the
  twelve cut ones.
- Two existing tests needed a change because every test glossary now gets `entries-unused`: `TestLintHighLevelEntries`
  filters to the `entries` rule, and `TestLintHighLevelEntriesValid` gained a concept doc that names Run and Lane.

## Open issues

- `good-vibes docs lint --all` reports 11 `entries-unused` warnings for Phase 3 to clear by naming the term:
  `Unfilled section`, `Upgrade notice`, `Doc budget`, `Doc verdict`, `Derived file`, `Fence check`, `Base sync`,
  `Suggested cadence`, `Reviews checklist`, `Hosted dashboard`, `Resume plan`. The two pre-existing warnings from Task 1
  remain as well.
- The matcher scans raw visible lines, so a term slug inside a link destination counts as a name. The design did not ask
  to mask destinations; a later change can mask them if that false use becomes noise.

## Next-phase notes

- Phase 2 still needs the keep sentence in the skills, `AGENTS.md` template, and glossary template, then
  `good-vibes update` to refresh the managed copies.
- Phase 3 should name `Unfilled section` where `change-lifecycle.md` explains the `unfilled` error and `Upgrade notice`
  in `install.md`'s Upgrade section, then find a home for the other nine. Leave `GLOSSARY.md` untouched.
- Any change to an `entries-unused` message or description must regenerate `docs/reference/doc-front-matter.md`.

## Commit

feat(docs): flag glossary terms no doc uses

A glossary drifts toward code names that no reader meets. Warning when no living
doc names a term, and no doc links to it, keeps the glossary for words people
see without blocking the addition of real terms.
