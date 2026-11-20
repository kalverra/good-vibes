# Phase 2: Phase 2: Provider seam, GitHub adapter, and stack publisher

## Done

### Task 3: Add `change.PRTitle` (`internal/change/prbody.go`) and create `internal/publish` with the `Provider` interface, safe push state machine (`PublishedHead` lease check), base resolution and bottom-to-top stack planner, and `GitHubProvider` driving `gh` (`pr list`, `pr create`, `pr edit`) and `gh stack link` (gracefully handling `ErrStacksUnsupported`). Include unit tests for every push state, draft default vs. ready, idempotent updates, 3-branch stack linking, and cycle/unpushed-base refusals.

- Added `change.PRTitle` in `internal/change/prbody.go` (with tests in `internal/change/prbody_test.go`) extracting H1 titles from `ADRBody`, `Proposal`, fallback, or slug.
- Created `internal/publish` with `Provider`, `GitRepo`, `PR`, `PRRequest`, and `ErrStacksUnsupported` in `provider.go`.
- Implemented `PlanPush` and `SafePush` in `internal/publish/push.go` handling up-to-date, fast-forward, `--force-with-lease` against `PublishedHead`, and `ErrRemoteDiverged` refusal.
- Implemented base resolution, topological bottom-to-top stack planning, cycle/unpushed-base checks, and `Publish` orchestration in `internal/publish/plan.go` and `internal/publish/publish.go`.
- Implemented `GitHubProvider` in `internal/publish/github.go` driving `gh` and `gh stack link` (mapping exit code 9 / missing `gh stack` to `ErrStacksUnsupported`), plus unit tests across `push_test.go`, `github_test.go`, and `publish_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 3

- CLI (`good-vibes pr`), revision-aware `loadPRBodySourceAt`, and TUI landing screen integration can now call `publish.Publish` with `publish.NewGitHubProvider()` and `change.PRTitle`.

## Files touched

- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/publish/github.go`
- `internal/publish/github_test.go`
- `internal/publish/helpers_test.go`
- `internal/publish/plan.go`
- `internal/publish/provider.go`
- `internal/publish/publish.go`
- `internal/publish/publish_test.go`
- `internal/publish/push.go`
- `internal/publish/push_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: no checks configured
- Rounds used: 1 of 2; verify failures: 4
