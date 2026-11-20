# Task 3: Add `change.PRTitle` (`internal/change/prbody.go`) and create `internal/publish` with the `Provider` interface, safe push state machine (`PublishedHead` lease check), base resolution and bottom-to-top stack planner, and `GitHubProvider` driving `gh` (`pr list`, `pr create`, `pr edit`) and `gh stack link` (gracefully handling `ErrStacksUnsupported`). Include unit tests for every push state, draft default vs. ready, idempotent updates, 3-branch stack linking, and cycle/unpushed-base refusals.

## Done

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

- CLI (`good-vibes pr`), revision-aware `loadPRBodySourceAt`, and TUI landing screen integration can now call `publish.Publish` with `publish.NewGitHubProvider()` and `change.PRTitle`.

## Commit

Add internal/publish package and change.PRTitle

Introduces the provider-agnostic PR publishing, safe push, and stack planning layer along with the GitHub CLI adapter and deterministic PR title extraction so the CLI and landing screen can push and stack PRs safely.
