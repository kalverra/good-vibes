# Task 2

## Done

- Added `DoneProvenance` (`Touched`, `Related`) and `DoneOptions.Provenance` in `internal/change/done.go`, threading them through `PlanDone` and `renderADR` to `docs.RenderDecision`.
- Added `Repo.ChangedBetween(base, head)` in `internal/gitx/gitx.go` to return sorted project-relative slash paths between two revisions without touching the git index.
- Updated `internal/cli/done.go` to scan docs once per `done` call and populate `DoneOptions.Provenance` from `run.Base` to `run.Branch`/`HEAD`, falling back to `Files touched` bullets in `changes/<slug>/handoffs/phase-*.md`.
- Excluded `changes/<slug>`, `.good-vibes`, and `docs` from `Touched` while collapsing remaining file paths to parent directories (keeping top-level filenames), and collected `Related` living doc IDs from changed paths and `summary.md` `## Docs checked`.
- Added unit and CLI tests in `internal/gitx/gitx_test.go`, `internal/change/done_test.go`, and `internal/cli/cli_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `docs/decisions/<slug>.md` produced by `good-vibes done` now carries `touched` and `related` front matter, ready for `Scan.ForPaths` and `good-vibes docs for` in the next task.
