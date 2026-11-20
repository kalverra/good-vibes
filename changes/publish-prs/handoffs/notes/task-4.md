# Task 4

## Done

- Made `loadPRBodySource` and `resolvePRBodyLinks` in `internal/cli/prbody.go` revision-aware via `loadPRBodySourceAt` and `resolvePRBodyLinksAt`, reading from `repo.ShowAt(rev, ...)` and resolving permalinks via `repo.LastCommitWithPath(rev, ...)` when publishing a branch while keeping `good-vibes pr-body` unchanged for `HEAD`/disk.
- Added `App.PublishProvider` in `internal/cli/cli.go` and registered the `pr` command in `groupRuns`.
- Implemented `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, run state persistence (`PublishedHead`, `PR`), and `refs/good-vibes/<slug>/*` checkpoint ref cleanup while keeping local branches intact.
- Added integration and internal tests in `internal/cli/publish_test.go` and `internal/cli/publish_internal_test.go` covering single publish with replay and cleanup, idempotent updates with `--ready`/`--base`, batch/stacked/`--all` publishing with `ErrStacksUnsupported` fallback, and revision-aware GitHub permalinks while `HEAD` remains on `main`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `renderPRForRevision` (`internal/cli/publish.go`) and `resolvePublishProvider` are ready to be reused by `internal/cli/land.go` for the landing screen `OpenPR` callback and `implement.final.land = "pr"`.

## Commit

Add standalone pr command and revision-aware PR body

This lets users push finished run branches and open or update stacked pull requests directly from the CLI, rendering ADR bodies and GitHub permalinks from the pushed branch even when the main checkout remains on trunk.
