---
id: adr-pr-body-quality
title: Make PR bodies visual, concise, and link cleanly on GitHub
type: decision
summary: Require a Mermaid overview diagram in close-out (informed by the proposal's diagram when one exists), carry it into the ADR, and feature it first in `## Changes`.
touched:
    - .agents/skills/gv-close
    - internal/change
    - internal/cli
    - internal/gitx
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/publish
    - internal/templates/files/skills/close
related:
    - agent-access
    - change-lifecycle
    - commands
    - orchestrated-runs
area: release
closed: "2026-11-20"
---

# Make PR bodies visual, concise, and link cleanly on GitHub

## Context

Published pull requests built from closed changes (for example, `smartcontractkit/pr-triage` #68 and #69) have four
recurring problems that slow down reviewers:

- **No visual overview.** PR bodies pull Mermaid diagrams only from the proposal's Decision section. Proposals often
  omit diagrams or go stale during implementation, and close-out does not draw one, so `## Changes` ends up as a wall of
  text.
- **Redundant and misfiled `## Changes` bullets.** Each un-leaded Consequences bullet repeats its opening sentence or
  80-character prefix in `<summary>` and again verbatim inside `<details>`. Plain-text category headers (`Harder:`,
  `Revisit:`) are missed, gluing the label onto the previous bullet and dumping trade-offs into `## Changes` instead of
  `## Notes`.
- **Noise from `"Touched areas"`.** PR bodies append a collapsed directory list from the ADR's `touched` metadata, which
  duplicates GitHub's Files Changed tab.
- **Broken `Docs:` links on GitHub.** Remote URL parsing rejects SSH host aliases, falling back to bare relative paths
  (which 404 in a GitHub PR description) and dropping Proposal and Design permalinks.

```mermaid
flowchart LR
  PROP[Proposal Decision] -.->|optional, pre-impl| ADR[ADR]
  CLOSE[Close-out prose] -->|no diagram, plain headers missed| ADR
  ADR --> RENDER[PR body renderer]
  REMOTE[Git remote alias] -.->|unmatched| REL[Broken relative link]
  RENDER --> PR["Text-heavy PR body<br/>(duplicated details, Touched areas, 404 Docs link)"]
  REL --> PR
```

## Goals and non-goals

**Why now:** Every published change already posts this PR body on GitHub. Fixing the close-out input, renderer, and link
resolver now makes every future PR immediately scannable with working links.

**Success looks like:**

- Close-out requires a Mermaid diagram that visualizes the overall changes, informed by the proposal's diagram when
  present and updated to reflect what actually shipped.
- Closing a change carries that diagram into the ADR, and the PR body leads `## Changes` with it (falling back to
  Decision diagrams for older ADRs).
- `## Changes` omits `"Touched areas"`, never repeats the `<summary>` text verbatim inside `<details>`, and routes both
  bold and plain-text `Harder:` / `Revisit:` / `Risk:` consequences into `## Notes`.
- The `Docs:` footer emits working GitHub permalinks for Proposal, Design, and ADR even when the git remote uses an SSH
  host alias, and never emits bare relative paths that 404 in GitHub PRs.
- `touched` remains in ADR front matter so offline `docs for` path lookups keep working.

**Non-goals:**

- Removing `touched` from ADR front matter or rewriting `docs for` to walk git history.
- Supporting non-GitHub forges (GitLab, Bitbucket) or generating live diff-anchor links.
- Backfilling diagrams into existing historical ADRs.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[Proposal Decision] -.->|optional diagram| B2[ADR]
    B3[Close-out] -->|prose only| B2
    B2 --> B4[PR body: duplicated details + Touched areas + broken links]
  end
  subgraph After
    A1[Proposal diagram] -.->|informs| A2[Close-out: required Mermaid diagram]:::new
    A2 --> A3[ADR]
    A3 --> A4["PR body: diagram first + clean details + Notes"]:::new
    A5[Remote / SSH alias / CLI fallback] --> A6[GitHub permalinks: Proposal · Design · ADR]:::new
    A6 --> A4
  end
  classDef new stroke-width:3px
```

Require a Mermaid overview diagram in close-out (informed by the proposal's diagram when one exists), carry it into the
ADR, and feature it first in `## Changes`. In the PR body renderer, drop `"Touched areas"`, parse both bold and
plain-text Consequences category headers, and avoid repeating `<summary>` text inside `<details>`. For `Docs:` links,
resolve GitHub repository URLs across SSH host aliases (with CLI fallback when needed) and omit bare relative links when
publishing to GitHub.

**Why this way.** Requiring the diagram at close-out captures what actually shipped rather than pre-implementation
guesses, while reusing the existing close-out turn instead of adding a new LLM step at PR time. Keeping `touched` in ADR
front matter preserves fast offline `docs for` lookups without cluttering PR descriptions. Resolving SSH aliases and
falling back to the GitHub CLI fixes permalinks for real multi-account setups without asking users to rewrite their git
remotes.

**Complexity is `medium`** because the change coordinates across four seams—close-out contract and prompts, ADR
assembly, PR body parsing/rendering, and GitHub remote/permalink resolution—whose formats must stay aligned.

**Risk is `medium`** because close-out validation gates closing every change and remote/SSH alias resolution relies
partly on mocks and external CLI behavior, though unit tests cover the rendering and parsing rules.

## Consequences

Easier:

- **Reviewing PRs:** PR descriptions now lead `## Changes` with a post-implementation Mermaid diagram from
  `## Overview`, omit `"Touched areas"`, avoid repeating `<summary>` text inside `<details>`, and route both bold and
  plain-text `Harder:` and `Revisit:` bullets into `## Notes`.
- **Publishing from SSH-aliased remotes:** `GitHubBaseURL` resolves SSH host aliases via `ssh -G`, and
  `resolvePRBodyLinksAt` falls back to `gh repo view --json url` so `Docs:` permalinks work without rewriting git
  remotes.

Harder:

- **Closing a change:** Every `closeout.md` must now start with `## Overview` containing a `mermaid` fence, so manual
  close-outs and custom `implement.prompts.closeout` overrides fail validation until updated.

Revisit:

- **Forge and enterprise host support:** `GitHubBaseURL` still matches only `github.com`, and `good-vibes pr` omits
  `Docs:` completely when neither `ssh -G` nor `gh repo view` resolves a GitHub URL.

## Alternatives considered

- **Enforcing Mermaid diagrams in `proposal.md` instead of `closeout.md`:** Proposal diagrams capture pre-implementation
  intent and can go stale. Requiring the diagram at close-out reflects what actually shipped and reuses the existing
  close-out turn.
- **Removing `touched` from ADR front matter:** `good-vibes docs for` depends on `touched` for fast offline ADR lookup.
  Dropping `"Touched areas"` only in `RenderPRBody` keeps `docs for` working without walking git history.
- **Parsing `~/.ssh/config` in Go instead of calling `ssh -G`:** OpenSSH config supports `Include`, `Match`, and
  wildcard host rules that are error-prone to reimplement. Calling `ssh -G` matches `git` behavior and stays fast in
  tests behind an injectable host resolver.

## Implementation notes

- **Test fixture and prompt updates:** Adding `## Overview` required updating minimal `closeout.md` test fixtures across
  `internal/change`, `internal/orchestrate`, and `internal/cli`, plus `internal/orchestrate/prompts/closeout.md`.
  Omitting relative `Docs:` links under `requireAbsolute` also required updating local bare-remote tests in
  `internal/cli`.
- **External CLI fallbacks:** `ssh -G` and `gh repo view` fail gracefully when absent or unauthenticated, so
  `good-vibes pr-body` still works offline with relative paths while `good-vibes pr` omits `Docs:` rather than emitting
  404 links.
- **Renamed-then-deleted files:** `LastCommitWithPath` now uses `--diff-filter=d` instead of `--diff-filter=AM`, which
  resolves commits for renamed change files before `done` deletes them.

## Follow-ups

- Support GitHub Enterprise hostnames in `GitHubBaseURL` by matching configured enterprise hosts instead of hardcoding
  `github.com`.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: close-out, repair, auto-close, and landing behavior described there
  matches the updated close-out contract and publish link policy without enumerating section names or remote-parsing
  internals. (agy@gemini-4-neon-medium)
- docs/guides/agent-access.md — still true: describes `good-vibes guide` and stub installation mechanics without
  duplicating the contents of `gv-close/SKILL.md`. (agy@gemini-4-neon-medium)
