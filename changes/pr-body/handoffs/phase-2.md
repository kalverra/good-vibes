# Phase 2: Phase 2: GitHub permalinks, `good-vibes pr-body` CLI command, and living docs

## Done

### Task 2: Add `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink.go` and wire `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and `internal/cli/cli.go` (resolving ADR first, falling back to active change files, and resolving Proposal/Design/ADR permalinks with offline fallback), with tests in `internal/gitx/permalink_test.go` and `internal/cli/prbody_test.go`.

- Added `GitHubBaseURL` and `LastCommitWithPath` on `*gitx.Repo` in `internal/gitx/permalink.go` to parse GitHub SSH/HTTPS remotes and resolve the last commit SHA where a path existed (including deleted change files).
- Added unit tests for `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink_test.go`.
- Added `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and registered it in `internal/cli/cli.go`, resolving ADRs first, falling back to active change files (`proposal.md`, `closeout.md`, `summary.md`), and resolving Proposal/Design/ADR permalinks with offline relative-path fallback.
- Added CLI tests in `internal/cli/prbody_test.go` covering closed changes with GitHub permalinks, custom `--remote`, active changes offline, closed changes without remotes, and unknown/invalid slug errors.

### Task 3: Docs: regenerate `docs/reference/commands.md` via `good-vibes docs generate` and document `good-vibes pr-body` in `docs/concepts/change-lifecycle.md`.

- Regenerated `docs/reference/commands.md` via `go run ./cmd/good-vibes docs generate` to add `good-vibes pr-body <slug> [--remote <name>]`.
- Documented `good-vibes pr-body` (ADR-first resolution with active change fallback, GitHub permalink resolution across deleted change files, and offline relative-path fallback) under `## Drafting a PR body` in `docs/concepts/change-lifecycle.md`.
- Verified with `go run ./cmd/good-vibes docs lint` (0 errors) and `go run ./cmd/good-vibes docs generate --check` (ok).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

- Task 3 can document `good-vibes pr-body <slug> [--remote origin]` in the living docs (`docs/`) and run `good-vibes docs lint`.

### Task 3

- All Phase 2 tasks are complete; ready for final checks and close-out.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/cli/cli.go`
- `internal/cli/prbody.go`
- `internal/cli/prbody_test.go`
- `internal/gitx/permalink.go`
- `internal/gitx/permalink_test.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: docs 1.1s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
