---
slug: github-host-port
run: 20261125-021325-github-host-port
outcome: done
generated: 2026-11-25T02:41:20Z
---

# Run summary: github-host-port

## Outcome

- Status: done
- Branch: github-host-port
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 25m11s
- Cost: $0.77
- Fresh input tokens: 627495
- Cache read tokens: 10349947
- Cache write tokens: 102079
- Output tokens: 98937

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 1088857 | $0.41 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 10089601 | $0.36 |

## Phases

### Phase 1: GitHub adapter answers repo URL and permalinks

Tasks:

- [x] Add `publish.Links` and implement `GitHubProvider.RepoURL` and `Permalink` through `p.exec`, moving the remote parsers and their table tests from `gitx/permalink_test.go`, with adapter tests for every branch in the RepoURL flow
- [x] Add `gitx.Repo.RemoteURL` with tests for a named remote, the default `origin`, a missing remote, and a non-repo dir

Phase totals: 2 checkpoints, 7m54s, $0.10, 2138591 input / 28686 output / 1970506 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `publish.Links` and implement `GitHubProvider.RepoURL` and `Permalink` through `p.exec`, moving the remote parsers and their table tests from `gitx/permalink_test.go`, with adapter tests for every branch in the RepoURL flow

- Added `publish.Links` with `RepoURL` and `Permalink`.
- Implemented `GitHubProvider.RepoURL` and `Permalink` in `internal/publish/github_links.go`; both `ssh -G` and
  `gh repo view` run through the provider's injected exec with a 5 second timeout.
- Moved the GitHub remote parsing rules and the literal-remote table cases from `gitx/permalink_test.go` into publish
  tests, with adapter tests covering every `RepoURL` branch through a recording exec fake.
- Added a nil-safe `runCommand` helper so provider commands other than `gh` share the same exec fallback.

### Task 2: Add `gitx.Repo.RemoteURL` with tests for a named remote, the default `origin`, a missing remote, and a non-repo dir

- Added `gitx.Repo.RemoteURL(remote)`, which defaults an empty remote to `origin` and returns `"", false` outside a
  repo, for a missing remote, or for an empty URL.
- `GitHubBaseURL` now reads its remote URL through `RemoteURL` instead of running `git remote get-url` itself.
- Added `TestRemoteURL` covering a named remote, the default `origin`, a missing remote, and a non-repo dir.

### Phase 2: CLI asks the forge provider for links

Tasks:

- [x] Embed `Links` in `publish.Provider`, add `c.forgeLinks`, and switch `resolvePRBodyLinksAt` and `renderPRForRevision` to take `publish.Links`. Delete `ghRepoViewURL`, `prLinkOptions`, `gitx.GitHubBaseURL`, `resolveSSHHost`, and `SetSSHHostResolver`, and rename `gitx/permalink.go` to `history.go`. Make `fakePublishProvider` answer link questions. Add cli tests for both link modes, nil links, a non-repo dir, and `publish.provider = ""` with a literal GitHub remote.
- [x] Add the hostile `gh` and `ssh` PATH guard to `internal/cli/testmain_test.go`, and give every test it flags an offline fake `Links`, starting with `TestPRBodyClosedChangeOfflineWithoutRemote`, `TestRenderPRForRevisionOmitsRelativeLinksWithoutGitHubRemote`, and `TestPRSinglePublishReplayCleanupAndRevisionAwareBody`
- [x] Docs: amend `ARCHITECTURE.md` Code map "Entry and flow" so the `publish` line and node say it also answers forge link questions (repo URL, permalinks), and check that `docs/reference/commands.md` `pr-body` and `docs/concepts/change-lifecycle.md` "Drafting a PR body" still describe the lookup order

Phase totals: 4 checkpoints, 16m34s, $0.65, 8692904 input / 66298 output / 8170279 cache read / 102079 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: it mentions `pr-body` permalinks only as a reason for the replay commit shape. It says nothing about who resolves the URL, and the change does not touch run state or replay. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `pr-body` paragraph lists the same order (literal `github.com` remote, `ssh -G` alias, `gh repo view`), the last non-deleted commit, relative paths offline, and `pr` omitting the footer. All of it matches `GitHubProvider.RepoURL` and `resolvePRBodyLinksAt`. (claude@claude-sonnet-5-5)
