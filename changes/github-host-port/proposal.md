---
slug: github-host-port
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
depends_on:
    - change-record
amends:
    - architecture
complexity: medium
risk: medium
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
