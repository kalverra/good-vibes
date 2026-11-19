# Task 1

## Done

- Added `CoversOverlap`, `RootDocs`, and `RootDocIgnore` to `config.LintConfig` in `internal/config/config.go`, with severity validation for `docs.lint.covers_overlap` and `docs.lint.root_docs` and doublestar glob validation for `docs.lint.root_doc_ignore`.
- Added default values (`covers_overlap = "warn"`, `root_docs = "warn"`, `root_doc_ignore = []`) under `[docs.lint]` in `internal/config/defaults.toml`, regenerated `docs/reference/config.md` (`config-keys`), and added config validation tests in `internal/config/config_test.go`.
- Implemented `lintCoversOverlap` in `internal/docs/overlap.go` and `lintRootDocs` in `internal/docs/rootdocs.go`, wired both into `Scan.Lint` in `internal/docs/lint.go`, and added unit tests in `internal/docs/overlap_test.go` and `internal/docs/rootdocs_test.go`.

## Deviations

- `defaults.toml` defines `covers_overlap`, `root_docs`, and `root_doc_ignore` as uncommented defaults under `[docs.lint]` rather than adding duplicate rows in the `# docgen:keys-begin` / `# docgen:keys-end` block, because `tools/docgen`'s `buildKeyRows` scrapes uncommented `[docs.lint]` keys directly and rejects `docgen:keys` rows that already have uncommented defaults.
- Updated `TestLintNamePaths` in `internal/docs/docs_test.go` to set `cfg.Lint.RootDocs = "off"` because its fixture places a test `notes.md` file at the project root.

## Open issues

- None.

## Next-phase notes

- Running `good-vibes docs lint --all` with the new `covers_overlap = "warn"` default surfaces 5 existing overlap warnings in `docs/` (`docs/guides/git-hooks.md`, `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, `docs/reference/doc-front-matter.md`, `docs/reference/config.md`); they are warnings only and do not fail `docs lint`.
