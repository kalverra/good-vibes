## Done

- `publish.Provider` now embeds `Links`, and `GitHubProvider` answers `RepoURL` and `Permalink` through its
  `ExecFunc`.
- `cli` resolves PR body links through `c.forgeLinks` and `publish.Links`, and keeps link lookup on when
  `publish.provider = ""`.
- Removed the duplicate forge logic from `gitx` and `cli`: `GitHubBaseURL`, its parsers, `resolveSSHHost`/
  `SetSSHHostResolver`, `ghRepoViewURL`, `prLinkOptions`, and `resolvePRBodyLinks`. `LastCommitWithPath` now lives in
  `gitx/history.go`.
- Both publish fakes implement `Links`. New cli tests cover absolute links, relative fallback on disk and at a
  revision, nil links, a non-repo dir, and `publish.provider = ""` with a literal GitHub remote.
- `TestMain` puts hostile `gh` and `ssh` scripts first on `PATH`; any call is logged and fails the package.

## Deviations

- The design says to rename `permalink.go` to `history.go`. `history.go` already existed for decision history, so
  `LastCommitWithPath` moved into it and `permalink.go` was deleted. The design's gitx paragraph now says this.
- `renderPRForRevision` gained only the `publish.Links` parameter and passes `context.Background()` to
  `resolvePRBodyLinksAt`; the publish callbacks still discard their own `ctx`.

## Open issues

None.

## Next-phase notes

- No forge knowledge remains in `gitx`. It now only reads git, including `RemoteURL`.
- `forgeLinks` returns nil when the injected provider errors or is nil, so a test that injects a failing provider gets
  relative links rather than an error from link lookup.
- The hostile `PATH` guard covers the whole `internal/cli` test binary. A test that genuinely needs `gh` or `ssh` must
  inject a fake, or the run fails and prints the logged argv.

## Commit

Route PR body links through the forge provider

Forge URL parsing and permalink formatting lived in two packages, and only the publish provider could be injected in
tests. Embedding Links in Provider gives tests one seam and keeps link lookup working when publishing is disabled.
