# Task 2

## Done

- Verified `docs/reference/config.md` is up to date via `good-vibes docs generate` (`docs generate --check` and `docs generate` both report `ok`).
- Documented `covers-overlap` and `root-doc` rules, exempt meta-files, and `docs.lint.covers_overlap` / `docs.lint.root_docs` / `docs.lint.root_doc_ignore` config keys in `docs/reference/doc-front-matter.md` and `docs/concepts/living-docs.md`.
- Added explicit `related` links on the three intentional cross-type overlapping pairs (`docs/reference/doc-front-matter.md` -> `living-docs`, `docs/guides/git-hooks.md` -> `change-lifecycle`, `docs/guides/herdr.md` -> `implement-sessions`), reducing `good-vibes docs lint --all` from 5 warnings to 2 pre-existing same-type warnings (`0 error(s)`).

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `good-vibes docs lint --all` still reports 2 pre-existing same-type `covers-overlap` warnings (`docs/concepts/orchestrated-runs.md` vs `docs/concepts/implement-sessions.md` on `internal/tui`, and `docs/reference/config.md` vs `docs/reference/commands.md` on `tools/docgen`).
