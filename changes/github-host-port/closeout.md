# Close-out

## Overview

`publish.Provider` is now the one port for forge questions. A new `Links` interface answers "what is this repo's web
URL" and "what is the permalink to this file at this commit", and it is embedded in `Provider`, so every fake must
answer both. The GitHub adapter owns remote parsing, SSH alias resolution, the `gh repo view` fallback, and the blob URL
format, all through its injected runner. `gitx` keeps only git reads, and CLI tests fail if anything starts a real `gh`
or `ssh`.

```mermaid
flowchart LR
  subgraph before[Before]
    CLI1[cli: pr, pr-body] --> GITX1[gitx: parse remote, ssh -G, last commit]
    CLI1 --> GH1[bare gh repo view]
    CLI1 --> FMT1[inline blob URL]
    TESTS1[cli tests] -.->|fake covers push/PR only| CLI1
    TESTS1 -.->|real process| GH1
  end

  subgraph after[After]
    CLI2[cli: pr, pr-body] --> LINKS[publish.Links]
    CLI2 --> GITX2[gitx: RemoteURL, LastCommitWithPath]
    LINKS --> ADP[GitHub adapter: parse remote, ssh -G, gh repo view, blob format]
    ADP --> RUN[injected runner: gh and ssh]
    TESTS2[cli tests] -.->|fake Links| LINKS
    TESTS2 --> GUARD[hostile gh and ssh on PATH]
  end
```

## Consequences

- Easier: PR body links now have one seam. A test that injects a provider controls repo URL and permalinks, so a
  half-wired fake cannot pass.
- Easier: CLI tests are hermetic. `internal/cli` installs hostile `gh` and `ssh` scripts first on `PATH` and fails the
  package on any call, so a developer's `GH_REPO` or a CI box that resolves the scratch repo can no longer change test
  outcomes.
- Easier: a new forge or GitHub Enterprise host has one place to land: another `Links` implementation, not edits in
  `gitx`, `cli`, and the link formatter.
- Harder: CLI tests no longer exercise the real GitHub link path. `gh` and `ssh` argv, order, timeouts, and fallback
  branches are pinned only by adapter tests with a recording `ExecFunc`.
- Harder: any new `internal/cli` test that renders PR links inside a git repo must inject a fake `Links`, even when the
  remote is not GitHub, because the real provider falls through to `gh repo view`.
- Revisit: whether the hostile-`PATH` guard should also run on Windows, where it currently returns early.
- Revisit: `publish.provider = ""` still resolves GitHub links for `pr-body`, but the config reference does not say so.

## Alternatives considered

- **A separate `App.ForgeLinks` injector beside `App.PublishProvider`.** Rejected: two seams to remember, and missing
  one is exactly the bug the single-publish test exposed.
- **Export the `gitx` SSH hook and add a `gh` hook to the CLI.** Rejected: it would make tests hermetic but leave GitHub
  rules spread across three packages.
- **Keep a separate "host" interface beside the provider.** Rejected: it recreates the half-covered seam and gives every
  fake two places to answer.
- **Run `git remote get-url` inside the adapter.** Rejected: it would put git reads in `publish`. `Links` takes the
  remote URL instead, and `gitx.Repo.RemoteURL` supplies it.
- **Drop `ctx` from `RepoURL`.** Rejected: the two external lookups have 5 second timeouts, and a caller that cancels a
  publish should cancel them too.

## Implementation notes

- The design said to rename `gitx/permalink.go` to `history.go`, but `history.go` already held decision history.
  `LastCommitWithPath` moved into the existing file and `permalink.go` was deleted.
- The final review added a `ctx` to `renderPRForRevision` and passed each publish callback's context into link lookup.
  The design's interface already carried `ctx`, so this closed a gap rather than changing the shape.
- Phase 1 briefly kept the old `gitx` parsers so the build stayed green while `cli` still called
  `gitx.GitHubBaseURL`. Phase 2 removed them; no duplicate forge logic remains.
- The `Links` interface takes a remote URL, not a remote name. The adapter never shells out to `git`, and `gitx` never
  learns what a GitHub URL looks like.
- `RepoURL` still falls through to `gh repo view` when an SSH alias resolves somewhere other than `github.com`,
  matching the old lookup order.
- `forgeLinks` returns nil when the injected provider errors or is nil. Callers then fall back to relative paths, or to
  no links when `pr` requires absolute ones.

## Follow-ups

- **Document that `pr-body` ignores `publish.provider = ""` for links.** `docs/reference/config.md` and
  `docs/reference/commands.md` say `""` disables publishing; neither says `pr-body` still resolves GitHub permalinks
  through the GitHub provider. A small docs change should state it.
- **Run the manual SSH alias check.** The design asks for a real repo with an SSH alias remote to confirm `pr-body`
  prints the same permalinks before and after. Adapter tests use a fake runner, so this is the only end-to-end check of
  the real `ssh -G` path, and the handoffs do not record it.
- **Add Windows coverage for the hostile-`PATH` guard.** `installHostilePath` returns early on Windows and
  `TestHostilePathIsFirst` skips there, leaving the hermetic guarantee untested on that platform.
- **Land the next forge through `Links`.** New forges and GitHub Enterprise hosts were a non-goal. Adding one should
  mean a new `Links` implementation and a provider choice, with no changes in `gitx` or the link formatter.
