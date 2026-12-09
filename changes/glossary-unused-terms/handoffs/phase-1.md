# Phase 1: Phase 1: Add the glossary lint rules

## Done

### Task 1: Add `max_entry_words` to the high-level doc config (default 60 for the glossary, 0…

- Added `MaxEntryWords` / `max_entry_words` to `config.HighLevelDoc`, rejected negative values in `Validate`, and set the
  default to 60 for the glossary and 0 for architecture and readme.
- Added the `entries-length` warning in `lintHighLevelDoc`: it cuts each entry at `_Avoid:_`, counts `strings.Fields`, and
  always reports at warn level so a changed glossary does not turn the finding into an error.
- Registered `entries-length` in `docs.LintRules`, regenerated `docs/reference/config.md` and
  `docs/reference/doc-front-matter.md`, and added tests for the cap, the zero off switch, file-guarded docs, and severity.

### Task 2: Add the `entries-unused` tree-wide rule as a `Scan` method: build the use text from…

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

### Task 1

None in the feature. The gate required two unrelated Markdown fixes: the closed-change link in this proposal now points
at the `trim-high-level-docs` ADR instead of its deleted change folder, and two links in that ADR now resolve beside the
file. `rumdl` reflowed both files.

### Task 2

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

### Task 1

- `docs lint --all` still shows two pre-existing warnings outside this task: a short summary in
  `docs/decisions/release/build-version.md` and the orchestration area over its ADR cap.

### Task 2

- `good-vibes docs lint --all` reports 11 `entries-unused` warnings for Phase 3 to clear by naming the term:
  `Unfilled section`, `Upgrade notice`, `Doc budget`, `Doc verdict`, `Derived file`, `Fence check`, `Base sync`,
  `Suggested cadence`, `Reviews checklist`, `Hosted dashboard`, `Resume plan`. The two pre-existing warnings from Task 1
  remain as well.
- The matcher scans raw visible lines, so a term slug inside a link destination counts as a name. The design did not ask
  to mask destinations; a later change can mask them if that false use becomes noise.

## Next-phase notes

### Task 1

- Add `entries-unused` to `docs.LintRules` after `entries-length`, then regenerate the rule reference again.
- `highLevelConfig()` in `internal/docs/docs_test.go` now gives the test glossary `MaxEntryWords: 60`, so later tests may
  rely on that default.
- The generated config reference now documents `max_entry_words`; keep the `docgen:keys` row and the defaults example in
  step when the key changes.

### Task 2

- Phase 2 still needs the keep sentence in the skills, `AGENTS.md` template, and glossary template, then
  `good-vibes update` to refresh the managed copies.
- Phase 3 should name `Unfilled section` where `change-lifecycle.md` explains the `unfilled` error and `Upgrade notice`
  in `install.md`'s Upgrade section, then find a home for the other nine. Leave `GLOSSARY.md` untouched.
- Any change to an `entries-unused` message or description must regenerate `docs/reference/doc-front-matter.md`.

## Files touched

- `docs/decisions/docs/trim-high-level-docs.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docgen.go`
- `internal/docs/docs_test.go`
- `internal/docs/entries_unused_internal_test.go`
- `internal/docs/entries_unused_test.go`
- `internal/docs/lint.go`
- `internal/docs/rules.go`
- `internal/docs/testdata/glossary-pretrim/glossary.txt`
- `internal/docs/testdata/glossary-pretrim/use.txt`
- `internal/markdown/visible.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, lint 11.9s, markdown 200ms, test 30.1s, tidy 0s, docs 400ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 1
