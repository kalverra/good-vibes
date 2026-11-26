---
id: adr-pr-body
title: Draft a concise PR body from a change's ADR
type: decision
summary: Add a deterministic renderer that reads a change's ADR (or its active proposal and close-out/summary before close) and formats it into the compact `## Intent`, `## Changes`, `## Notes` PR template, exposed through a thin CLI command.
touched:
    - internal/change
    - internal/cli
    - internal/gitx
related:
    - change-lifecycle
    - commands
    - orchestrated-runs
area: release
closed: "2026-11-19"
---

# Draft a concise PR body from a change's ADR

## Context

When a change finishes and `good-vibes done` folds it into an ADR, opening a pull request still leaves the author to
write the PR description by hand. Pasting the whole ADR is too long for a quick review—it includes goals, non-goals,
follow-ups, and doc checklists—while writing a summary from scratch repeats work the change already captured.

```mermaid
flowchart LR
  ADR["ADR<br/>(Context, Decision + Mermaid,<br/>Consequences, touched)"] -.->|copy & trim by hand| PR[PR description]
```

Yet the ADR already contains the exact pieces of a 30-second-scannable PR description (the shape used in `pr-review`
descriptions):

- **Intent:** the problem and chosen direction from the ADR's Context and Decision prose.
- **Visual flow:** the Before/After or updated Mermaid diagrams already drawn in the Decision.
- **Key details & trade-offs:** the Consequences and touched areas that tell a reviewer what else moved and what to
  watch out for.

## Goals and non-goals

**Why now:** teams open a PR for every finished change today, and `publish-prs` will need a reusable PR body builder
later. Shipping the ADR-to-PR-body renderer on its own gives immediate value via the CLI without waiting on stacked runs
or provider adapters.

**Success looks like:**

- One command drafts a concise Markdown PR body for a change slug, reading its ADR first and falling back to the active
  change's proposal and close-out/summary when `done` has not run yet.
- The drafted body follows the compact `pr-review` description shape so a reviewer grasps the PR in 30 seconds:
  - `## Intent` — 2–3 sentences covering context, problem, and fix, without narrating the diff.
  - `## Changes` — up to 2 Mermaid diagrams carried from the Decision (captioned), followed by collapsed `<details>`
    blocks for remaining notable changes and touched areas (with valid GitHub spacing around `<summary>`).
  - `## Notes` — 0–3 bullets of trade-offs, risks, or non-obvious decisions from Consequences (omitted when empty).
  - A compact footer with deterministic permalinks to the **Proposal**, **Design** (resolved from the last commit where
    each existed, so links still work after `good-vibes done` deletes the change folder), and **ADR** when the repo has
    a GitHub remote, falling back cleanly when offline or uncommitted.
- Rendering is purely deterministic in code: fast, offline, repeatable, and zero extra LLM turns.
- Output writes clean Markdown to stdout so it pipes directly into `gh pr create --body-file -`, clipboard tools, or
  future `publish-prs`.

**Non-goals:**

- Pushing branches, opening or updating PRs on GitHub, or managing stacked PRs. That is `publish-prs`.
- Generating live GitHub diff-anchor links or running an LLM to narrate raw git diffs.
- Changing the ADR structure or `good-vibes done`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[ADR or active change] -.->|manual rewrite| B2[PR body]
  end
  subgraph After
    A1[ADR or active change] --> A2["Deterministic PR body renderer<br/>(Intent, Changes + Mermaid + details, Notes)"]:::new
    A2 --> A3[CLI stdout / future publish-prs]:::new
  end
  classDef new stroke-width:3px
```

Add a deterministic renderer that reads a change's ADR (or its active proposal and close-out/summary before close) and
formats it into the compact `## Intent`, `## Changes`, `## Notes` PR template, exposed through a thin CLI command. It
keeps prose tight, carries over up to two Mermaid diagrams from the Decision, wraps secondary changes in collapsed
`<details>` blocks, omits empty sections, and links back to the ADR for full history.

**Why this way.** Reusing the ADR in code costs zero LLM tokens and stays instant and testable, unlike adding an agent
turn to re-summarize a diff whose intent is already written down. Shaping it into the three-section template beats
pasting the raw ADR, which buries the reviewer's 30-second view under goals, non-goals, and doc checklists.

**Why `easy`.** The work is a pure Markdown-to-Markdown transformation over existing ADR and change structures plus a
thin CLI command and doc update, with narrow context and no state machine, concurrency, or git invariants.

## Consequences

- **What got easier:** Authors can pipe `good-vibes pr-body <slug>` straight into `gh pr create --body-file -` instead
  of trimming an ADR by hand, and future `publish-prs` automation can call `change.RenderPRBody` directly.
- **What got harder:** Output richness depends on standard ADR and proposal headings (`Context`, `Decision`,
  `Consequences`, and `touched:` front matter); older or free-form ADRs produce sparser PR bodies.
- **What we would revisit:** Supporting non-GitHub remote URL formats if teams host repositories on GitLab or Bitbucket.

## Alternatives considered

- **Pasting the raw ADR or calling an LLM on the git diff:** Rejected because raw ADRs bury reviewers under goals,
  non-goals, and doc checklists, while an LLM turn adds cost, latency, and non-determinism for intent the ADR already
  records.
- **Adding a PR-body flag to `good-vibes done`:** Rejected so `done` stays focused on closing changes and authors can
  draft PR bodies at any time for already-closed ADRs or active changes.
- **Multi-forge permalink builders upfront:** Rejected guessing GitLab or Bitbucket blob URL formats before they are
  needed; GitHub SSH/HTTPS remotes cover the primary workflow and other remotes fall back to relative paths.

## Implementation notes

- Implementation matched the design with no deviations.
- In shallow git clones where pre-deletion history is missing, `LastCommitWithPath` cannot resolve deleted `proposal.md`
  or `design.md` commits and omits those footer links while keeping the ADR link.
- Offline or non-GitHub repositories fall back to repo-relative links for files on disk and omit links to deleted change
  files.
- GitHub does not render Markdown backticks inside `<summary>`, so `RenderPRBody` converts inline code spans in
  `<summary>` to `<code>` tags and pads `<details>` blocks with blank lines.

## Follow-ups

- Wire `change.RenderPRBody` into `publish-prs` when implementing automated PR creation and updates.
- Add non-GitHub forge URL formatting in `internal/gitx` if GitLab or Bitbucket remotes are added to the workflow.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: `internal/gitx/permalink.go` only adds read-only remote URL parsing
  and path-history lookup for `good-vibes pr-body`, leaving orchestrated runs, worktree management, checkpoints, and the
  statement that pushing and opening PRs are not automated intact. (agy@gemini-4-hydrogen-high)
