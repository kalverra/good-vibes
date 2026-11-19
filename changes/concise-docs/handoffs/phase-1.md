# Phase 1: Phase 1: Add coverage-overlap and root-doc signals to `docs lint`

## Done

### Task 1: Add `covers_overlap`, `root_docs`, and `root_doc_ignore` to `config.LintConfig` in `internal/config/config.go` and `internal/config/defaults.toml` (including `docgen:keys` rows and severity validation), and implement `lintCoversOverlap` (`internal/docs/overlap.go`) and `lintRootDocs` (`internal/docs/rootdocs.go`) wired into `Scan.Lint` in `internal/docs/lint.go`, with unit tests covering same-type overlap, linked vs. unlinked cross-type overlap, standard root meta-files, high-level docs, ignore globs, and severity levels.

- Added `CoversOverlap`, `RootDocs`, and `RootDocIgnore` to `config.LintConfig` in `internal/config/config.go`, with severity validation for `docs.lint.covers_overlap` and `docs.lint.root_docs` and doublestar glob validation for `docs.lint.root_doc_ignore`.
- Added default values (`covers_overlap = "warn"`, `root_docs = "warn"`, `root_doc_ignore = []`) under `[docs.lint]` in `internal/config/defaults.toml`, regenerated `docs/reference/config.md` (`config-keys`), and added config validation tests in `internal/config/config_test.go`.
- Implemented `lintCoversOverlap` in `internal/docs/overlap.go` and `lintRootDocs` in `internal/docs/rootdocs.go`, wired both into `Scan.Lint` in `internal/docs/lint.go`, and added unit tests in `internal/docs/overlap_test.go` and `internal/docs/rootdocs_test.go`.

### Task 2: Docs: regenerate `docs/reference/config.md` via `good-vibes docs generate`, document `covers-overlap` and `root-doc` in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`, and add explicit `related` links on any intentional overlapping pairs in this repo so `good-vibes docs lint --all` has no new warnings.

- Verified `docs/reference/config.md` is up to date via `good-vibes docs generate` (`docs generate --check` and `docs generate` both report `ok`).
- Documented `covers-overlap` and `root-doc` rules, exempt meta-files, and `docs.lint.covers_overlap` / `docs.lint.root_docs` / `docs.lint.root_doc_ignore` config keys in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`.
- Added explicit `related` links on the three intentional cross-type overlapping pairs (`docs/reference/doc-front-matter.md` -> `living-docs`, `docs/guides/git-hooks.md` -> `change-lifecycle`, `docs/guides/herdr.md` -> `implement-sessions`), reducing `good-vibes docs lint --all` from 5 warnings to 2 pre-existing same-type warnings (`0 error(s)`).

## Deviations

### Task 1

- `defaults.toml` defines `covers_overlap`, `root_docs`, and `root_doc_ignore` as uncommented defaults under `[docs.lint]` rather than adding duplicate rows in the `# docgen:keys-begin` / `# docgen:keys-end` block, because `tools/docgen`'s `buildKeyRows` scrapes uncommented `[docs.lint]` keys directly and rejects `docgen:keys` rows that already have uncommented defaults.
- Updated `TestLintNamePaths` in `internal/docs/docs_test.go` to set `cfg.Lint.RootDocs = "off"` because its fixture places a test `notes.md` file at the project root.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- Running `good-vibes docs lint --all` with the new `covers_overlap = "warn"` default surfaces 5 existing overlap warnings in `docs/` (`docs/guides/git-hooks.md`, `docs/concepts/orchestrated-runs.md`, `docs/guides/herdr.md`, `docs/reference/doc-front-matter.md`, `docs/reference/config.md`); they are warnings only and do not fail `docs lint`.

### Task 2

- `good-vibes docs lint --all` still reports 2 pre-existing same-type `covers-overlap` warnings (`docs/concepts/orchestrated-runs.md` vs `docs/concepts/implement-sessions.md` on `internal/tui`, and `docs/reference/config.md` vs `docs/reference/commands.md` on `tools/docgen`).

## Files touched

- `docs/concepts/living-docs.md`
- `docs/guides/git-hooks.md`
- `docs/guides/herdr.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/docs/lint.go`
- `internal/docs/overlap.go`
- `internal/docs/overlap_test.go`
- `internal/docs/rootdocs.go`
- `internal/docs/rootdocs_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: docs 500ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
