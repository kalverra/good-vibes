---
slug: review-prs
status: proposed
created: 2026-11-13
complexity: high
risk: high
depends_on: [publish-prs, design-accept]
---

# Review proposals and designs in stage PRs on GitHub

## Context

On a team, the proposal and the design are where people decide what to build. Today none of that discussion touches
good-vibes. A person opens a PR with the proposal by hand, people comment and approve there, and then someone runs
`good-vibes accept <slug> --by <names>`, typing the approvers' names from memory. Nothing checks that those people
approved anything. When reviewers leave comments, someone copies them into an agent session to revise the document, then
answers each thread by hand.

```mermaid
flowchart LR
  W[proposal written] -.->|by hand| PR[PR opened]
  PR --> C[comments + approvals]
  C -.->|copy by hand| S[agent revises]
  S -.->|by hand| PR
  C -.->|type names| A[good-vibes accept]
```

Each dashed arrow is a step that a person does and can get wrong.

## Goals and non-goals

**Why now:** the flow is meant to be collaborative, and on teams that collaboration happens on GitHub. `publish-prs`
builds the GitHub seam for implementation PRs; proposals and designs can use the same seam.

**Success looks like:**

- Each change moves through **separate PRs per stage**: a proposal PR, then a design PR, then the implementation PR from
  `publish-prs`. Each merges to the main branch when accepted, so the main branch shows every accepted change.
- One command opens a stage PR with only that stage's document, a title and body built from it, and a label for the
  stage.
- Acceptance comes from the PR: the approvers on GitHub become the recorded acceptors, and the PR link is recorded too.
  A check can confirm the recorded acceptors match GitHub's approvers.
- One command gathers a stage PR's open review threads so an agent can revise the document and reply to each thread.
- When `doc-review` exists, its findings can be posted to the stage PR as a review.
- `status` and the panel show each change's stage PR and its state.
- The implementation PR links back to the proposal and design PRs.
- **GitHub is optional.** With it off, every step works as it does today: local files, local `accept`, no PRs.

**Non-goals:**

- Providers other than GitHub. They plug into the `publish-prs` seam later.
- A single PR that carries a change through every stage.
- Merging stage PRs, or enforcing branch protection. GitHub settings do that.
- Running agents automatically on PR events in CI. The design can leave room for it.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BW[doc] -.-> BPR[PR by hand]
    BPR -.->|type names| BA[accept]
  end
  subgraph After
    P[proposal] --> PP[proposal PR]:::new
    PP -->|approvals| PA[accepted, approvers recorded]:::new
    PA --> D[design] --> DP[design PR]:::new
    DP -->|approvals| DA[design accepted]:::new
    DA --> I[implement] --> IP[implementation PR<br/>publish-prs]
    PP & DP -.->|review threads| AG[agent revises + replies]:::new
  end
  classDef new stroke-width:3px
```

Add an optional GitHub layer on top of the existing lifecycle, using the provider seam from `publish-prs`. It opens one
PR per stage, reads approvals into `accept` and the design acceptance from `design-accept`, and hands review threads to
the authoring agent's skill. The local commands stay the source of truth. GitHub supplies who approved and where, and
saves the copy-paste.

**Why this way.** Separate PRs per stage keep each review on one question, give GitHub approvals a single meaning, and
put accepted plans on the main branch where everyone can see them. One PR that grows from proposal to code mixes "should
we build this" with code review, and new pushes clear earlier approvals. Making GitHub the only path would break solo
and offline use, so it stays an optional layer.

**Why `hard`.** It ties lifecycle states to an outside system that changes on its own: PRs merge, close, get new pushes,
and lose approvals. The implementer must keep local state and GitHub consistent, handle partial failures, and keep the
GitHub-off path unchanged, across the CLI, skills, the status feed, and the panel.
