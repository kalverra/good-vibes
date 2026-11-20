# Phase 3: Phase 3: Reliable GitHub permalinks across SSH aliases and publish

## Done

### Task 6: Extend `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to resolve SSH host aliases via local `ssh -G <host>` and update `LastCommitWithPath` to use `--diff-filter=d`, with unit tests for alias resolution and deleted-file history

- Extended `Repo.GitHubBaseURL` in `internal/gitx/permalink.go` to parse SCP-style and `ssh://` remotes with non-literal hosts and resolve them locally via `ssh -G <host>`, returning `https://github.com/<owner>/<repo>` when the resolved `hostname` is `github.com`.
- Added an unexported `resolveSSHHost` field on `Repo` (`internal/gitx/gitx.go`) and `Repo.SetSSHHostResolver` (`internal/gitx/export_test.go`) for parallel-safe unit test injection.
- Updated `Repo.LastCommitWithPath` in `internal/gitx/permalink.go` to use `--diff-filter=d` instead of `--diff-filter=AM`.
- Added unit tests in `internal/gitx/permalink_test.go` covering SSH alias resolution (SCP-style, `ssh://`, case-insensitive `github.com`, non-GitHub host, lookup failure, and fast-path skip) and renamed-then-deleted file history.

### Task 7: Update `resolvePRBodyLinksAt` in `internal/cli/prbody.go` and `renderPRForRevision` in `internal/cli/publish.go` to fall back to `gh repo view --json url` when git remote parsing fails and omit bare relative links when publishing to GitHub, with unit tests

- Added `prLinkOptions` (`requireAbsolute`, `ghRepoURL`) to `resolvePRBodyLinksAt` in `internal/cli/prbody.go`, falling back to `gh repo view --json url -q .url` (`ghRepoViewURL`) when `Repo.GitHubBaseURL` returns `false` inside a git repository.
- Updated `resolvePRBodyLinksAt` to return empty `change.PRBodyLinks` when `requireAbsolute` is true and no GitHub base URL can be resolved, while preserving offline relative paths for `good-vibes pr-body`.
- Updated `renderPRForRevision` in `internal/cli/publish.go` to pass `prLinkOptions{requireAbsolute: true}` so GitHub PR bodies omit `Docs:` rather than emitting 404 relative links.
- Added unit tests in `internal/cli/prbody_internal_test.go` and `internal/cli/publish_internal_test.go` covering the `gh` fallback, `requireAbsolute` link omission, fast-path skip when `GitHubBaseURL` succeeds, and `renderPRForRevision` without a GitHub remote.

### Task 8: Docs: update `docs/concepts/change-lifecycle.md` and `docs/reference/commands.md` for diagram-first PR bodies, removal of `"Touched areas"`, and SSH-alias / GitHub permalink resolution

- Updated `docs/concepts/change-lifecycle.md` (`## Drafting a PR body`) to describe diagram-first `## Changes` rendering from `Overview` (with `Decision` fallback), removal of `"Touched areas"`, SSH host alias resolution via `ssh -G`, `gh repo view` fallback, last non-deleted commit permalinks, and `pr` omitting `Docs:` when no GitHub URL resolves.
- Updated `docs/reference/commands.md` (`### Pull requests`) to document `pr-body` section structure, `"Touched areas"` omission, SSH-alias and `gh repo view` permalink resolution, and offline vs. `pr` fallback behavior.

## Deviations

### Task 7

- Also updated `TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain` in `internal/cli/land_test.go` and `TestPRSinglePublishReplayCleanupAndRevisionAwareBody` in `internal/cli/publish_test.go` because both tests use a local bare-repo remote and previously asserted the bare relative `Docs: [ADR](...)` link that `renderPRForRevision` now omits.

## Open issues

None.

## Next-phase notes

### Task 6

The remaining Phase 3 tasks in `internal/cli/prbody.go` and `internal/cli/publish.go` can now rely on `Repo.GitHubBaseURL` for SSH host aliases and `Repo.LastCommitWithPath` for renamed-then-deleted files, and add the `gh repo view` fallback and `requireAbsolute` link policy.

### Task 7

The remaining Phase 3 documentation task can now document the `gh repo view` fallback and `requireAbsolute` publish behavior alongside SSH host alias resolution.

### Task 8

All Phase 3 tasks and living docs are complete.

## Files touched

- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/cli/land_test.go`
- `internal/cli/prbody.go`
- `internal/cli/prbody_internal_test.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`
- `internal/gitx/export_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/permalink.go`
- `internal/gitx/permalink_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7, task-8
- Verify: verify passed: docs 1.7s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 2
