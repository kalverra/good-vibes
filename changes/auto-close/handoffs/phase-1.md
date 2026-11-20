# Phase 1: Phase 1: Config, run state, and shared provenance

## Done

### Task 1: Add `implement.closeout.auto_close` (default `true`) to `internal/config/config.go`, `internal/config/defaults.toml`, and config tests, and add `CloseState` (`ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`), `Run.Close`, `CloseLine`, and `Checkpoint.Close` to `internal/orchestrate/state.go`.

- Added `AutoClose bool` (`toml:"auto_close"`) to `config.CloseoutConfig` in `internal/config/config.go` and set `auto_close = true` under `[implement.closeout]` in `internal/config/defaults.toml`.
- Added default, key-list, and override assertions for `implement.closeout.auto_close` in `internal/config/config_test.go`.
- Added `ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`, `CloseState`, `Run.Close`, `Checkpoint.Close`, and `CloseLine(run *Run)` to `internal/orchestrate/state.go`.
- Added `TestCloseStateRoundTrip` and `TestCloseLine` to `internal/orchestrate/state_test.go`.

### Task 2: Move the pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`) from `internal/cli/done.go` into `internal/change/provenance.go`, wire `internal/cli/done.go` to use them, and add unit tests in `internal/change` covering git-diff dirs, handoff fallback, and `Docs checked` related doc IDs.

- Moved pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`, and supporting path/bullet helpers) from `internal/cli/done.go` into `internal/change/provenance.go`.
- Wired `internal/cli/done.go` (`doneProvenance` and `gatherChangedPaths`) to call `change.BuildDoneProvenance` and `change.HandoffFilesTouched`.
- Added unit tests in `internal/change/provenance_test.go` covering git-diff directory collapsing, handoff `Files touched` fallback, and `Docs checked` related doc IDs.

## Deviations

None.

## Open issues

### Task 1

- None. `docs/reference/config.md` will need to be regenerated/updated in the docs phase (or when `docgen` runs) to include `implement.closeout.auto_close`.

## Next-phase notes

### Task 1

- `CloseLine` formats `CloseDone` with `ADRPath` as `closed (<adr_path>)`, `CloseSkipped` with `Reason` as `skipped (<reason>)`, and `CloseFailed` with `Reason` as `failed (<reason>)`, omitting the parenthetical when the detail string is empty.

### Task 2

- `internal/orchestrate` can call `change.BuildDoneProvenance(changesRel, docsRel, slug, scan, changedPaths, ch)` directly with worktree-relative `changedPaths` (or `change.HandoffFilesTouched(ch.HandoffsDir())` fallback) without importing `internal/cli`.

## Files touched

- `internal/change/provenance.go`
- `internal/change/provenance_test.go`
- `internal/cli/done.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 11.1s, test 2m17.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
