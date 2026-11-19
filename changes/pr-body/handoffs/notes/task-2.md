## Done

- Added `GitHubBaseURL` and `LastCommitWithPath` on `*gitx.Repo` in `internal/gitx/permalink.go` to parse GitHub SSH/HTTPS remotes and resolve the last commit SHA where a path existed (including deleted change files).
- Added unit tests for `GitHubBaseURL` and `LastCommitWithPath` in `internal/gitx/permalink_test.go`.
- Added `good-vibes pr-body <slug> [--remote origin]` in `internal/cli/prbody.go` and registered it in `internal/cli/cli.go`, resolving ADRs first, falling back to active change files (`proposal.md`, `closeout.md`, `summary.md`), and resolving Proposal/Design/ADR permalinks with offline relative-path fallback.
- Added CLI tests in `internal/cli/prbody_test.go` covering closed changes with GitHub permalinks, custom `--remote`, active changes offline, closed changes without remotes, and unknown/invalid slug errors.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 3 can document `good-vibes pr-body <slug> [--remote origin]` in the living docs (`docs/`) and run `good-vibes docs lint`.
