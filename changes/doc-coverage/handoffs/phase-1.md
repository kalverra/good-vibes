# Phase 1: Phase 1: Name what a doc covers

## Done

### Task 1: Add `covers` to `docs.FrontMatter` and the `covers` lint rule in `internal/docs/coverage.go` (plain path, no duplicates, exists, not on a decision doc, changed level when the missing path is in `Changed`), called from `lintDoc`; update `docs/reference/doc-front-matter.md` (field table and lint rules) and the Front matter section of `docs/concepts/living-docs.md`, and add the **Coverage** term to `GLOSSARY.md`

- Added `Covers []string` to `docs.FrontMatter` with `yaml:"covers,omitempty"`, so strict decoding accepts the key.
- Added `internal/docs/coverage.go` with `lintCovers`: it rejects an empty entry, a glob, an absolute path, a path that
  leaves the project, and the project root; it rejects a duplicate after `path.Clean`; it rejects an entry that does not
  exist; and it rejects `covers` on a `decision` doc.
- A missing entry uses the changed level when the doc changed, or when the entry or a path under it is in
  `LintOptions.Changed`; drift from before the change stays at the existing level.
- Called `lintCovers` from `lintDoc`. `Lint` now passes a second `addAt` closure so one rule can pick a severity per
  finding; `changedSeverity` is the small helper behind it.
- Added `internal/docs/coverage_test.go` for loading, plain-path and duplicate findings, the four severity cases, the
  decision restriction, and a doc with no `covers`.
- Updated the `covers` row and lint-rule bullets in `docs/reference/doc-front-matter.md`, the Front matter section of
  `docs/concepts/living-docs.md`, and added the **Coverage** term to `GLOSSARY.md`.

## Deviations

### Task 1

- The design says `lint.go` gains one call. It also gains an `addAt` closure and a `changedSeverity` helper, because
  `lintDoc`'s single `add` closure bakes in the doc's severity and the missing-entry rule needs the changed level for an
  untouched doc.
- `coversProblem` also rejects `.`, the project root, which would cover every path. The design did not name it; it is the
  same hazard the Risks section warns about.

## Open issues

### Task 1

- The living-docs **Doc impact** section still describes today's map-and-touched-docs flow. Phase 2 owns the `Impact`
  list and must reword it then.
- `docs/reference/config.md` and the coverage report's `docs.coverage.ignore` table are not touched here; they belong to
  the phase that adds the report.

## Next-phase notes

### Task 1

- `changedUnder` in `coverage.go` is the prefix test the `Impact` function will reuse: a change hits an entry when the
  path equals it or sits under it. Keep the `internal/docsx` case out, since the test compares `entry + "/"`.
- `Scan.Impact` can read `Doc.Meta.Covers` directly; `lintCovers` does not clean or store entries, so `Impact` must
  `path.Clean` them the same way.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/living-docs.md`
- `docs/reference/doc-front-matter.md`
- `internal/docs/coverage.go`
- `internal/docs/coverage_test.go`
- `internal/docs/doc.go`
- `internal/docs/lint.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 6.3s, test 45.5s, docs 1.9s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
