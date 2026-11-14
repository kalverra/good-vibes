# Task 3 notes

## Done

- Deleted `Scan.Stale`, `LastChangeFunc`, `check.Options.LastChange`, `gitx.Repo.LastChangeDate`, the `docs stale`
  command, the source-glob lint, and the now-unused `docs.DateLayout`/`ValidDate`.
- Kept `sources` and `last_verified` in `FrontMatter` so old docs still load under strict decoding. Lint reports a
  `retired` finding at the configured level, and `docs lint --fix` removes both keys line-by-line without touching other
  keys, comments, or spacing.
- Stopped `RenderDecision`, the five doc templates, the architecture template, and the glossary template from writing
  `last_verified`. Removed the date plumbing that existed only for that field: `Decision.Date`, `DoneOptions.Today`, and
  the `docs template` date.
- Updated `docs/reference/doc-front-matter.md`, `docs/reference/commands.md`, and `docs/concepts/living-docs.md`, plus
  `README.md` and `docs/guides/git-hooks.md`, which also described the retired behavior.
- Ran `good-vibes docs lint --fix` over the repo, including every ADR and both high-level docs. `good-vibes check` now
  reports no `stale` or `retired` finding.

## Deviations

- The design said to run `--fix` over `docs/`. The scan also includes high-level docs, so cleaning `ARCHITECTURE.md` and
  `GLOSSARY.md` trips the high-level guard. The proposal now lists `amends: [architecture, glossary]`; their content is
  unchanged apart from the retired key.
- The design did not name `Decision.Date` or `DoneOptions.Today`. Both existed only to fill `last_verified`, so they were
  removed with the write, along with the `renderADR` date parameter and the CLI call that passed it.
- `README.md` and `docs/guides/git-hooks.md` were outside the three named docs. Both named `docs stale`, `sources`, or
  `last_verified`, so leaving them would have described a system that no longer exists.

## Open issues

- `sources` and `last_verified` still parse on purpose. A later change can drop them from `FrontMatter` once projects
  have run `docs lint --fix`.
- `docs lint --fix` computes the changed set before rewriting, so a migration does not turn an old doc's unrelated
  warnings into errors just because the fix touched it.

## Next-phase notes

- `good-vibes docs lint --all`, `good-vibes check`, `go test ./...`, and `golangci-lint run ./...` pass in this tree.
- No code or current doc mentions `docs stale`, `Scan.Stale`, or a stale scan. The only remaining `last_verified` prose
  is in the historical ADR `docs/decisions/adr-close-out.md`, which stays as written.
