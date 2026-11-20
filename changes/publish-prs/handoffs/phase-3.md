# Phase 3: Phase 3: Standalone `pr` command and revision-aware PR body

## Done

### Task 4: Make `loadPRBodySource` and `resolvePRBodyLinks` (`internal/cli/prbody.go`) revision-aware (reading from `repo.ShowAt(rev, ...)` and `LastCommitWithPath(rev, ...)` when publishing a branch while keeping `pr-body` unchanged for `HEAD`), add `App.PublishProvider`, and implement `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, checkpoint ref cleanup, and integration tests covering single, batch, stacked, and idempotent publishes.

- Made `loadPRBodySource` and `resolvePRBodyLinks` in `internal/cli/prbody.go` revision-aware via `loadPRBodySourceAt` and `resolvePRBodyLinksAt`, reading from `repo.ShowAt(rev, ...)` and resolving permalinks via `repo.LastCommitWithPath(rev, ...)` when publishing a branch while keeping `good-vibes pr-body` unchanged for `HEAD`/disk.
- Added `App.PublishProvider` in `internal/cli/cli.go` and registered the `pr` command in `groupRuns`.
- Implemented `good-vibes pr [slug...]` (`--all`, `--draft`, `--ready`, `--base`, `--remote`, `--dry-run`) in `internal/cli/publish.go` with checkpoint replay, run state persistence (`PublishedHead`, `PR`), and `refs/good-vibes/<slug>/*` checkpoint ref cleanup while keeping local branches intact.
- Added integration and internal tests in `internal/cli/publish_test.go` and `internal/cli/publish_internal_test.go` covering single publish with replay and cleanup, idempotent updates with `--ready`/`--base`, batch/stacked/`--all` publishing with `ErrStacksUnsupported` fallback, and revision-aware GitHub permalinks while `HEAD` remains on `main`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 4

- `renderPRForRevision` (`internal/cli/publish.go`) and `resolvePublishProvider` are ready to be reused by `internal/cli/land.go` for the landing screen `OpenPR` callback and `implement.final.land = "pr"`.

## Files touched

- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/prbody.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`

## Run log

- Mode: 
- Checkpoints: task-4
- Verify: verify passed: lint 5.5s, test 1m13.9s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
