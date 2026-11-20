## Done

- Moved pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`, and supporting path/bullet helpers) from `internal/cli/done.go` into `internal/change/provenance.go`.
- Wired `internal/cli/done.go` (`doneProvenance` and `gatherChangedPaths`) to call `change.BuildDoneProvenance` and `change.HandoffFilesTouched`.
- Added unit tests in `internal/change/provenance_test.go` covering git-diff directory collapsing, handoff `Files touched` fallback, and `Docs checked` related doc IDs.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `internal/orchestrate` can call `change.BuildDoneProvenance(changesRel, docsRel, slug, scan, changedPaths, ch)` directly with worktree-relative `changedPaths` (or `change.HandoffFilesTouched(ch.HandoffsDir())` fallback) without importing `internal/cli`.

## Commit

Move ADR provenance helpers to internal/change

Extract pure provenance collection from internal/cli so both the CLI and orchestrator auto-close can share one implementation without violating package layering.
