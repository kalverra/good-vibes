---
slug: pr-body-quality
status: implementing
created: "2026-11-20"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-20T21:59:05Z"
complexity: medium
risk: medium
---

# Make PR bodies visual, concise, and link cleanly on GitHub

## Context

Published pull requests built from closed changes (for example, `smartcontractkit/pr-triage` #68 and #69) have four recurring problems that slow down reviewers:

- **No visual overview.** PR bodies pull Mermaid diagrams only from the proposal's Decision section. Proposals often omit diagrams or go stale during implementation, and close-out does not draw one, so `## Changes` ends up as a wall of text.
- **Redundant and misfiled `## Changes` bullets.** Each un-leaded Consequences bullet repeats its opening sentence or 80-character prefix in `<summary>` and again verbatim inside `<details>`. Plain-text category headers (`Harder:`, `Revisit:`) are missed, gluing the label onto the previous bullet and dumping trade-offs into `## Changes` instead of `## Notes`.
- **Noise from `"Touched areas"`.** PR bodies append a collapsed directory list from the ADR's `touched` metadata, which duplicates GitHub's Files Changed tab.
- **Broken `Docs:` links on GitHub.** Remote URL parsing rejects SSH host aliases, falling back to bare relative paths (which 404 in a GitHub PR description) and dropping Proposal and Design permalinks.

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

**Why now:** Every published change already posts this PR body on GitHub. Fixing the close-out input, renderer, and link resolver now makes every future PR immediately scannable with working links.

**Success looks like:**

- Close-out requires a Mermaid diagram that visualizes the overall changes, informed by the proposal's diagram when present and updated to reflect what actually shipped.
- Closing a change carries that diagram into the ADR, and the PR body leads `## Changes` with it (falling back to Decision diagrams for older ADRs).
- `## Changes` omits `"Touched areas"`, never repeats the `<summary>` text verbatim inside `<details>`, and routes both bold and plain-text `Harder:` / `Revisit:` / `Risk:` consequences into `## Notes`.
- The `Docs:` footer emits working GitHub permalinks for Proposal, Design, and ADR even when the git remote uses an SSH host alias, and never emits bare relative paths that 404 in GitHub PRs.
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

Require a Mermaid overview diagram in close-out (informed by the proposal's diagram when one exists), carry it into the ADR, and feature it first in `## Changes`. In the PR body renderer, drop `"Touched areas"`, parse both bold and plain-text Consequences category headers, and avoid repeating `<summary>` text inside `<details>`. For `Docs:` links, resolve GitHub repository URLs across SSH host aliases (with CLI fallback when needed) and omit bare relative links when publishing to GitHub.

**Why this way.** Requiring the diagram at close-out captures what actually shipped rather than pre-implementation guesses, while reusing the existing close-out turn instead of adding a new LLM step at PR time. Keeping `touched` in ADR front matter preserves fast offline `docs for` lookups without cluttering PR descriptions. Resolving SSH aliases and falling back to the GitHub CLI fixes permalinks for real multi-account setups without asking users to rewrite their git remotes.

**Complexity is `medium`** because the change coordinates across four seams—close-out contract and prompts, ADR assembly, PR body parsing/rendering, and GitHub remote/permalink resolution—whose formats must stay aligned.

**Risk is `medium`** because close-out validation gates closing every change and remote/SSH alias resolution relies partly on mocks and external CLI behavior, though unit tests cover the rendering and parsing rules.
