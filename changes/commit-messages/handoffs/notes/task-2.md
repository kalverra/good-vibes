# Task 2

## Done

- Rewrote `internal/orchestrate/commit.go` so `CommitPlans` (`task`, `phase`, `squash`, and final-gate commits) strips repeated `Phase <N>:` prefixes via `cleanPhaseName`, normalizes subjects via `normalizeSubject` (no backticks, no trailing punctuation, capitalized unless Conventional Commits, <=72 runes), wraps bodies at 72 columns via `wrapBody` (preserving fenced/indented code blocks, long tokens, and 2-space hanging list indents), and emits valid `Change`, `ADR`, `Phase`, and deduplicated `Ticket` trailers via `formatTrailers`.
- Implemented deterministic fallback formatting via `fallbackSubject` when `CommitSubject`/`CommitBody` are empty, carrying overflow or additional sentences into the wrapped commit body.
- Updated `internal/orchestrate/commit_test.go` with unit and table-driven tests covering subject normalization, body wrapping, long multi-sentence TODO fallback, legacy runs without metadata, and rich metadata across `task`, `phase`, `squash`, and `final` checkpoints.
- Updated `internal/cli/commit_test.go` for the cleaned phase subjects and added `TestCommitTrailersParseWithGitInterpretTrailers` verifying `Change`, `ADR`, `Phase`, and `Ticket` with `git interpret-trailers --parse`.

## Deviations

- `wrapBody` takes only `body string` and uses the package constant `bodyWrapWidth` (72) directly to satisfy `golangci-lint`'s `unparam` check.

## Open issues

- None.

## Next-phase notes

- `CommitPlans` now consumes `Run.Title`, `Run.ADRPath`, `Run.Tickets`, `Checkpoint.CommitSubject`, and `Checkpoint.CommitBody`. Phase 2 can wire worker `## Commit` note parsing and checkpoint writers directly into these fields.
