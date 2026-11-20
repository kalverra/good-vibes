# Task 7 Notes

## Done

- Added `prLinkOptions` (`requireAbsolute`, `ghRepoURL`) to `resolvePRBodyLinksAt` in `internal/cli/prbody.go`, falling back to `gh repo view --json url -q .url` (`ghRepoViewURL`) when `Repo.GitHubBaseURL` returns `false` inside a git repository.
- Updated `resolvePRBodyLinksAt` to return empty `change.PRBodyLinks` when `requireAbsolute` is true and no GitHub base URL can be resolved, while preserving offline relative paths for `good-vibes pr-body`.
- Updated `renderPRForRevision` in `internal/cli/publish.go` to pass `prLinkOptions{requireAbsolute: true}` so GitHub PR bodies omit `Docs:` rather than emitting 404 relative links.
- Added unit tests in `internal/cli/prbody_internal_test.go` and `internal/cli/publish_internal_test.go` covering the `gh` fallback, `requireAbsolute` link omission, fast-path skip when `GitHubBaseURL` succeeds, and `renderPRForRevision` without a GitHub remote.

## Deviations

- Also updated `TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain` in `internal/cli/land_test.go` and `TestPRSinglePublishReplayCleanupAndRevisionAwareBody` in `internal/cli/publish_test.go` because both tests use a local bare-repo remote and previously asserted the bare relative `Docs: [ADR](...)` link that `renderPRForRevision` now omits.

## Open issues

None.

## Next-phase notes

The remaining Phase 3 documentation task can now document the `gh repo view` fallback and `requireAbsolute` publish behavior alongside SSH host alias resolution.

## Commit

Fall back to gh repo view and omit relative PR links

Git remotes using non-standard configurations may still fail remote parsing, and publishing relative paths to GitHub produces broken 404 links. Falling back to gh repo view recovers canonical permalinks when gh knows the repository, while requireAbsolute prevents good-vibes pr from emitting bare relative paths when no GitHub URL can be resolved.
