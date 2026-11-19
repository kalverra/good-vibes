# Phase 1: Phase 1: Standard commit formatter, trailers, and run metadata

## Done

### Task 1: Add `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject`/`CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`, populate the `Run` metadata from the proposal and `cfg.DecisionsDir` on run start and resume in `internal/orchestrate/run.go`, and add unit tests verifying legacy `state.json` compatibility and metadata snapshotting.

- Added `Title`, `ADRPath`, and `Tickets` (`omitempty`) to `orchestrate.Run` and `CommitSubject` and `CommitBody` (`omitempty`) to `orchestrate.Checkpoint` in `internal/orchestrate/state.go`.
- Added `runner.snapshotRunMetadata` in `internal/orchestrate/run.go` and called it in `runner.setup` right after `implement.Validate` so both new runs and resumed runs populate or backfill `Title`, `Tickets`, and `ADRPath` (via `cfg.DecisionsDir`).
- Added unit and run tests in `internal/orchestrate/state_test.go`, `internal/orchestrate/run_internal_test.go`, and `internal/orchestrate/run_test.go` covering legacy `state.json` loading, `omitempty` serialization, custom/disabled decision dirs, and metadata snapshotting on start and resume.

### Task 2: Rewrite `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and `final`) strips duplicated `Phase N:` prefixes, normalizes subjects (imperative, capitalized, no backticks or trailing period, <=72 chars), wraps bodies at 72 columns, emits valid git trailers (`Change`, `ADR`, `Phase`, `Ticket`), and falls back deterministically when `CommitSubject`/`CommitBody` are empty; update `internal/orchestrate/commit_test.go` and `internal/cli/commit_test.go` (including a `git interpret-trailers --parse` check).

- Rewrote `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and final-gate commits) strips repeated `Phase <N>:` prefixes via `cleanPhaseName`, normalizes subjects via `normalizeSubject` (no backticks, no trailing punctuation, capitalized unless Conventional Commits, <=72 runes), wraps bodies at 72 columns via `wrapBody` (preserving fenced/indented code blocks, long tokens, and 2-space hanging list indents), and emits valid `Change`, `ADR`, `Phase`, and deduplicated `Ticket` trailers via `formatTrailers`.
- Implemented deterministic fallback formatting via `fallbackSubject` when `CommitSubject`/`CommitBody` are empty, carrying overflow or additional sentences into the wrapped commit body.
- Updated `internal/orchestrate/commit_test.go` with unit and table-driven tests covering subject normalization, body wrapping, long multi-sentence TODO fallback, legacy runs without metadata, and rich metadata across `task`, `phase`, `squash`, and `final` checkpoints.
- Updated `internal/cli/commit_test.go` for the cleaned phase subjects and added `TestCommitTrailersParseWithGitInterpretTrailers` verifying `Change`, `ADR`, `Phase`, and `Ticket` with `git interpret-trailers --parse`.

## Deviations

### Task 2

- `wrapBody` takes only `body string` and uses the package constant `bodyWrapWidth` (72) directly to satisfy `golangci-lint`'s `unparam` check.

## Open issues

### Task 2

- None.

## Next-phase notes

### Task 1

- `Run.Title`, `Run.ADRPath`, and `Run.Tickets` are now populated on `Run` during `setup` (both start and resume), and `Checkpoint.CommitSubject`/`CommitBody` are ready for `CommitPlans` and checkpoint writers.

### Task 2

- `CommitPlans` now consumes `Run.Title`, `Run.ADRPath`, `Run.Tickets`, `Checkpoint.CommitSubject`, and `Checkpoint.CommitBody`. Phase 2 can wire worker `## Commit` note parsing and checkpoint writers directly into these fields.

## Files touched

- `internal/cli/commit_test.go`
- `internal/orchestrate/commit.go`
- `internal/orchestrate/commit_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 6.2s, test 51.7s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
