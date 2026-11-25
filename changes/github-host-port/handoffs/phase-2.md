# Phase 2: Phase 2: CLI asks the forge provider for links

## Done

### Task 3: Embed `Links` in `publish.Provider`, add `c.forgeLinks`, and switch `resolvePRBodyLinksAt` and `renderPRForRevision` to take `publish.Links`. Delete `ghRepoViewURL`, `prLinkOptions`, `gitx.GitHubBaseURL`, `resolveSSHHost`, and `SetSSHHostResolver`, and rename `gitx/permalink.go` to `history.go`. Make `fakePublishProvider` answer link questions. Add cli tests for both link modes, nil links, a non-repo dir, and `publish.provider = ""` with a literal GitHub remote.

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

### Task 4: Add the hostile `gh` and `ssh` PATH guard to `internal/cli/testmain_test.go`, and give every test it flags an offline fake `Links`, starting with `TestPRBodyClosedChangeOfflineWithoutRemote`, `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote`, and `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`

- `internal/cli/testmain_test.go` puts hostile `gh` and `ssh` scripts first on `PATH`, logs their argv, and fails the
  package when the log is non-empty.
- `TestHostilePathIsFirst` pins that install order and the scripts' executability, so the guard cannot disappear without
  a failure.
- The three previously flagged tests inject offline fakes: `TestPRBodyClosedChangeOfflineWithoutRemote` and
  `TestPRSinglePublishReplayCleanupAndRevisionAwareBody` use `newFakePublishProvider`, and
  `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote` uses `fakeLinks`.
- `go test -count=1 ./internal/cli/...` passes with an empty hostile log. A temporary bare `gh repo view` call fails
  the package and prints `gh repo view`, which proves the guard bites.

### Task 5: Docs: amend `ARCHITECTURE.md` Code map "Entry and flow" so the `publish` line and node say it also answers forge link questions (repo URL, permalinks), and check that `docs/reference/commands.md` `pr-body` and `docs/concepts/change-lifecycle.md` "Drafting a PR body" still describe the lookup order

- `ARCHITECTURE.md` Code map "Entry and flow" now draws `publish` as push, PR, stack, and forge links (repo URL,
  permalinks), and its prose says `publish` answers forge link questions.
- Checked `docs/reference/commands.md` (`pr-body`) and `docs/concepts/change-lifecycle.md` ("Drafting a PR body"):
  both still describe the literal `github.com` remote, then `ssh -G` alias resolution, then `gh repo view` order, and
  that order matches `GitHubProvider.RepoURL`. No edits were needed.
- `go run ./cmd/good-vibes docs lint` passes.

## Deviations

### Task 3

- The design says to rename `permalink.go` to `history.go`. `history.go` already existed for decision history, so
  `LastCommitWithPath` moved into it and `permalink.go` was deleted. The design's gitx paragraph now says this.
- `renderPRForRevision` gained only the `publish.Links` parameter and passes `context.Background()` to
  `resolvePRBodyLinksAt`; the publish callbacks still discard their own `ctx`.

### Task 4

- Task 3 already landed the guard and the three fakes. This task added the install-order test and verified the guard
  and the fakes end to end rather than rewriting them.

## Open issues

### Task 5

- Neither `docs/reference/commands.md` nor `docs/reference/config.md` says that `pr-body` link lookup stays on when
  `publish.provider = ""`. The behavior is intentional and unchanged, but the config text only says `""` disables
  publishing.

## Next-phase notes

### Task 3

- No forge knowledge remains in `gitx`. It now only reads git, including `RemoteURL`.
- `forgeLinks` returns nil when the injected provider errors or is nil, so a test that injects a failing provider gets
  relative links rather than an error from link lookup.
- The hostile `PATH` guard covers the whole `internal/cli` test binary. A test that genuinely needs `gh` or `ssh` must
  inject a fake, or the run fails and prints the logged argv.

### Task 4

- The guard covers the whole `internal/cli` test binary. Any new test that resolves PR links inside a git repo must
  inject a fake `Links`, even when the remote is not GitHub, because the real provider falls through to `gh repo view`.
- On Windows `installHostilePath` returns early, so `TestHostilePathIsFirst` skips there.

### Task 5

- The commands reference and the lifecycle concept need no change for the provider move because they describe
  user-visible behavior, not package ownership.
- If a later phase documents `publish.provider = ""`, say that pushes and PRs stop while `pr-body` still resolves
  GitHub links through the GitHub provider.

## Files touched

- `ARCHITECTURE.md`
- `internal/cli/prbody.go`
- `internal/cli/prbody_internal_test.go`
- `internal/cli/prbody_test.go`
- `internal/cli/publish.go`
- `internal/cli/publish_internal_test.go`
- `internal/cli/publish_test.go`
- `internal/cli/testmain_test.go`
- `internal/gitx/export_test.go`
- `internal/gitx/gitx.go`
- `internal/gitx/history.go`
- `internal/gitx/history_test.go`
- `internal/gitx/permalink.go`
- `internal/gitx/permalink_test.go`
- `internal/publish/helpers_test.go`
- `internal/publish/provider.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
