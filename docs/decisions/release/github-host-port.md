---
id: adr-github-host-port
title: Put GitHub repo URL and permalink lookup behind the forge provider
type: decision
summary: Grow the forge provider into the one port for forge questions.
touched:
    - ARCHITECTURE.md
    - internal/cli
    - internal/gitx
    - internal/publish
related:
    - architecture
    - commands
    - orchestrated-runs
area: release
closed: "2026-11-25"
---

# Put GitHub repo URL and permalink lookup behind the forge provider

## Context

`good-vibes pr` and `good-vibes pr-body` put GitHub permalinks to the proposal, design, and ADR in a PR body. Finding
the repo's GitHub URL takes three steps: parse the git remote, resolve an SSH host alias with `ssh -G`, and fall back to
`gh repo view`. Then the link code builds `https://github.com/<owner>/<repo>/blob/<sha>/<path>` itself.

None of that sits behind the forge provider. The provider already wraps every other `gh` call behind one injected
command runner, and CLI tests swap it for a fake. The URL lookup lives in three other places: remote parsing and
`ssh -G` in git helpers, `gh repo view` as a bare process call in the PR body code, and the blob URL format inline in
the CLI. Only the remote parser has a test hook, and it is private to the git package.

So CLI tests run the real `gh`. They pass only because `gh` fails on the test's scratch repo. To prove it, I put a fake
`gh` on `PATH` that prints a GitHub URL and ran the PR tests: the suite made 13 real `gh repo view` calls and three
tests failed. One of them, the single-publish test, already injects a fake provider. The fake covers pushing and PRs but
not links, so the injection point looks complete and is not. A developer with `GH_REPO` set, or a CI box where `gh`
resolves the scratch repo, gets the same failures.

```mermaid
flowchart LR
  PR[pr / pr-body] --> LINKS[link builder in cli]
  LINKS --> GITX[git helpers: parse remote, ssh -G]
  LINKS --> GH1[bare gh repo view]
  LINKS --> FMT[GitHub blob URL format]
  PUB[pr: push and open PR] --> PROV[forge provider: injected runner]
  PROV --> GH2[gh pr, gh auth, gh stack]
  TEST[CLI tests] -.->|fake| PROV
  TEST -.->|no seam: real process| GH1
  TEST -.->|no seam: real process| GITX
```

## Goals and non-goals

The provider is the forge seam, and `review-prs` plans to build on it. Fix the seam before more callers trust it.

Goals:

- The forge provider answers "what is this repo's web URL" and "what is the permalink to this file at this commit". The
  GitHub adapter does remote parsing, SSH alias resolution, and the `gh repo view` fallback through the same injected
  command runner it uses today.
- `pr` and `pr-body` get links from the provider the CLI already injects. A test that injects a fake provider controls
  every forge answer, and no CLI test starts `gh` or `ssh`.
- The lookup rules stay as they are: literal `github.com` remotes first, then SSH aliases, then `gh repo view`; `pr`
  drops the `Docs:` footer when no URL resolves, and `pr-body` falls back to repo-relative paths. `pr-body` keeps
  resolving links when `publish.provider` is off, as it does today.
- Git helpers keep only git reads: the remote's URL and the last commit that holds a path.

Success: the PR test suite passes with a fake `gh` on `PATH` that would resolve any repo, and the fake `gh` is never
called.

Non-goals:

- Loading a change's record (ADR or proposal, close-out, and summary) for the PR body. `change-record` owns that and
  lands first, since both changes edit the PR body code.
- New forges or GitHub Enterprise hosts. The `pr-body-quality` ADR deferred them; this change only gives them a place to
  land.
- Any change to the provider's push, PR, or stack behavior, or to `review-prs`.
- Run branch replay before publish (`run-branch-materialize`).

## Decision

Grow the forge provider into the one port for forge questions. Move GitHub URL resolution and the blob URL format out of
the git helpers and the CLI into the GitHub adapter, behind its existing runner. The PR body link step asks the port for
a base URL and a permalink, and asks git only which commit holds each file.

### Before

```mermaid
flowchart TD
  CLI[cli: pr, pr-body links] --> GITX[gitx: remote URL, GitHub parse, ssh -G, last commit]
  CLI --> GH[gh repo view: bare process]
  CLI --> FMT[blob URL format]
  CLI --> PROV[publish provider: PRs only]
  PROV --> RUN[injected runner]
```

### After

```mermaid
flowchart TD
  CLI[cli: pr, pr-body links] --> PROV[publish provider: PRs, repo URL, permalink]:::new
  CLI --> GITX[gitx: remote URL, last commit]
  PROV --> ADAPTER[GitHub adapter: parse remote, ssh -G, gh repo view, blob format]:::new
  ADAPTER --> RUN[injected runner: gh and ssh]
  classDef new stroke-width:3px
```

**Why this way.** A second, separate "host" interface beside the provider would give tests two seams to remember, and
the single-publish test shows that half-covered seams already fool people. Exporting the git package's private hook and
adding a `gh` hook to the CLI would make tests hermetic but leave GitHub rules spread over three packages. One port
keeps every GitHub fact in one adapter and every fake in one place.

**Why `medium` complexity.** The work spans the CLI, git helpers, the publish package, and the test harness, and must
keep three fallback sources and two link modes (`pr` absolute-only, `pr-body` relative fallback) exactly as they are.

**Why `medium` risk.** A mistake only breaks PR body links, not state. But once CLI tests use a fake, the real `gh` and
`ssh` path is covered only by adapter tests with a fake runner, so a wiring slip in the default path can ship unseen.

**Why amend `architecture`.** The code map says `publish` pushes branches and opens pull requests; it will also own
forge link lookup, and `gitx` stops knowing about GitHub.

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
- Phase 1 briefly kept the old `gitx` parsers so the build stayed green while `cli` still called `gitx.GitHubBaseURL`.
  Phase 2 removed them; no duplicate forge logic remains.
- The `Links` interface takes a remote URL, not a remote name. The adapter never shells out to `git`, and `gitx` never
  learns what a GitHub URL looks like.
- `RepoURL` still falls through to `gh repo view` when an SSH alias resolves somewhere other than `github.com`, matching
  the old lookup order.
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

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: it mentions `pr-body` permalinks only as a reason for the replay
  commit shape. It says nothing about who resolves the URL, and the change does not touch run state or replay.
  (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `pr-body` paragraph lists the same order (literal `github.com` remote,
  `ssh -G` alias, `gh repo view`), the last non-deleted commit, relative paths offline, and `pr` omitting the footer.
  All of it matches `GitHubProvider.RepoURL` and `resolvePRBodyLinksAt`. (claude@claude-sonnet-5-5)
