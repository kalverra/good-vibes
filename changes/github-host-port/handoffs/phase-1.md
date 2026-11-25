# Phase 1: Phase 1: GitHub adapter answers repo URL and permalinks

## Done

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

## Deviations

### Task 1

- The gitx parsers and `TestGitHubBaseURL` stay in place for this phase. `cli` still calls
  `gitx.GitHubBaseURL`, so removing the parsers now would break the build. The publish copy, the moved table tests, and
  the adapter tests are in place; Phase 2 deletes the gitx copy along with `GitHubBaseURL`.
- `parseSSHConfigHostname` takes a string instead of `[]byte`, because `ExecFunc` returns strings.

## Open issues

### Task 1

- Phase 2's "rename `gitx/permalink.go` to `history.go`" cannot work: `internal/gitx/history.go` already exists for
  decision history. Move `LastCommitWithPath` into that file and delete `permalink.go` instead.

## Next-phase notes

### Task 1

- `GitHubProvider` already satisfies `Links`. Embedding `Links` in `Provider` is a one-line interface change plus fake
  updates.
- `RepoURL` falls through to `gh repo view` for local-path and non-GitHub remotes, matching today's CLI fallback order.

### Task 2

- Phase 2 can delete `GitHubBaseURL` and the parsers without touching `RemoteURL`; it has no forge knowledge.
- `RemoteURL` is the only git read the CLI needs before calling `publish.Links.RepoURL`.

## Files touched

- `internal/gitx/permalink.go`
- `internal/gitx/remote.go`
- `internal/gitx/remote_test.go`
- `internal/publish/github.go`
- `internal/publish/github_links.go`
- `internal/publish/github_links_test.go`
- `internal/publish/provider.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 6.9s, test 1m35s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
