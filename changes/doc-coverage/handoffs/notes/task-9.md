# Task 9

## Done

- Added `covers` to every living doc that explains specific code: all four concepts, all three references, and the
  agent-access, docs-site, git-hooks, herdr, markdown, and tickets guides. Each entry names the packages or template
  files the doc's prose describes.
- Left `docs/guides/getting-started.md`, `docs/guides/install.md`, and `docs/runbooks/release.md` without `covers`: they
  walk commands or a release process, not the code behind them. `ARCHITECTURE.md` and `GLOSSARY.md` also stay unmapped.
- Added `docs.coverage.ignore` to `good-vibes.toml` with the defaults plus `internal/fsx` and `test/e2e/**`, the two
  folders left unmapped on purpose: the filesystem helper has no doc, and the e2e harness is test-only.
- `good-vibes docs coverage` now prints `all 40 code directories have a doc`; `good-vibes docs lint --all` prints `ok`;
  `good-vibes docs index` rewrote `docs/llms.txt` with no content change.

## Deviations

None. The design's "plain paths, no globs" rule held; file entries cover template subfolders without globs.

## Open issues

- The mappings lean on directory entries for large packages such as `internal/orchestrate` and `internal/herdr`. A diff
  in either lists two docs (the concept and the Herdr guide). That is accurate for now; watch the five-doc risk as the
  docs grow.

## Next-phase notes

- Phase 6 is the last phase. Future code changes now produce an impact list and a `## Docs checked` summary section
  with no further code changes.
- `tools/docgen` is mapped to both reference docs because it generates their tables. A change there should re-check
  both, and `docs generate --check` owns the actual table text.
- New docs under `docs/` should set `covers` when they explain code, then rerun `docs coverage`, `docs lint --all`, and
  `docs index`.
