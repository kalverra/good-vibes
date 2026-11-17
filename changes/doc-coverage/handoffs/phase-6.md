# Phase 6: Phase 6: Map this repo's docs

## Done

### Task 9: Add `covers` to every living doc under `docs/concepts`, `docs/reference`, `docs/guides`, and `docs/runbooks` that explains specific code, leaving `ARCHITECTURE.md` and `GLOSSARY.md` without it; set `docs.coverage.ignore` in `good-vibes.toml` if the defaults miss a directory we leave unmapped on purpose; run `good-vibes docs coverage` and `good-vibes docs lint --all`, and run `good-vibes docs index`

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

### Task 9

None. The design's "plain paths, no globs" rule held; file entries cover template subfolders without globs.

## Open issues

### Task 9

- The mappings lean on directory entries for large packages such as `internal/orchestrate` and `internal/herdr`. A diff
  in either lists two docs (the concept and the Herdr guide). That is accurate for now; watch the five-doc risk as the
  docs grow.

## Next-phase notes

### Task 9

- Phase 6 is the last phase. Future code changes now produce an impact list and a `## Docs checked` summary section
  with no further code changes.
- `tools/docgen` is mapped to both reference docs because it generates their tables. A change there should re-check
  both, and `docs generate --check` owns the actual table text.
- New docs under `docs/` should set `covers` when they explain code, then rerun `docs coverage`, `docs lint --all`, and
  `docs index`.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/concepts/implement-sessions.md`
- `docs/concepts/living-docs.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/guides/agent-access.md`
- `docs/guides/docs-site.md`
- `docs/guides/git-hooks.md`
- `docs/guides/herdr.md`
- `docs/guides/markdown.md`
- `docs/guides/tickets.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `docs/reference/doc-front-matter.md`
- `good-vibes.toml`

## Run log

- Mode: 
- Checkpoints: task-9
- Verify: verify passed: docs 1.4s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
