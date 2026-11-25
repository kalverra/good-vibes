# Task 1 handoff

## Done

- Added `publish.Links` with `RepoURL` and `Permalink`.
- Implemented `GitHubProvider.RepoURL` and `Permalink` in `internal/publish/github_links.go`; both `ssh -G` and
  `gh repo view` run through the provider's injected exec with a 5 second timeout.
- Moved the GitHub remote parsing rules and the literal-remote table cases from `gitx/permalink_test.go` into publish
  tests, with adapter tests covering every `RepoURL` branch through a recording exec fake.
- Added a nil-safe `runCommand` helper so provider commands other than `gh` share the same exec fallback.

## Deviations

- The gitx parsers and `TestGitHubBaseURL` stay in place for this phase. `cli` still calls
  `gitx.GitHubBaseURL`, so removing the parsers now would break the build. The publish copy, the moved table tests, and
  the adapter tests are in place; Phase 2 deletes the gitx copy along with `GitHubBaseURL`.
- `parseSSHConfigHostname` takes a string instead of `[]byte`, because `ExecFunc` returns strings.

## Open issues

- Phase 2's "rename `gitx/permalink.go` to `history.go`" cannot work: `internal/gitx/history.go` already exists for
  decision history. Move `LastCommitWithPath` into that file and delete `permalink.go` instead.

## Next-phase notes

- `GitHubProvider` already satisfies `Links`. Embedding `Links` in `Provider` is a one-line interface change plus fake
  updates.
- `RepoURL` falls through to `gh repo view` for local-path and non-GitHub remotes, matching today's CLI fallback order.

## Commit

Answer repo URL and permalinks in forge provider

Move GitHub remote parsing and permalink formatting behind publish.Links so the CLI can ask the injected provider
instead of running gh itself, keeping the literal, SSH alias, and gh fallback order.
