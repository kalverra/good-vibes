---
slug: default-review-standards
status: proposed
created: 2026-12-05
summary: Ship a coding-standards document in the binary as every reviewer's default standards, and let a user or project replace or extend it through the normal config layers.
complexity: medium
risk: medium
area: review
---

# Ship coding standards as the default review template

## Context

A reviewer gets standards only when someone configures `implement.review_context`, which is empty by default. A fresh
install sends reviewers no rules at all, only the category order in the prompt. This repo's reviews are good because one
person's user config points at a coding-standards file in a separate skills repo. A teammate, CI, or a new machine
without that file gets weaker reviews, and nothing tells them so.

The `hold-blocked-turns` run (2026-12-05) also showed the setup failing silently. Six of its nine final rounds ran
without the standards, because the slim resume prompt drops them. `converge-review-loop` fixes that case. But the
standards still live outside the product, so good-vibes can't ship, test, or improve its own review quality.

The layering is also awkward. A project's `review_context` replaces the user's list instead of adding to it, so a
project that wants one extra rule must copy the user's whole file. `review-and-security-docs` proposes a repo-owned
`REVIEW.md` for repo-specific rules. That covers what one repo cares about, not the general standards every review
needs.

```mermaid
flowchart LR
  NONE[fresh install] -->|nothing| R[reviewer]
  USER[user config: path to an outside file] -->|review_context| R
  PROJ[project review_context] -.->|replaces the user's list| USER
```

## Goals and non-goals

Goals:

- With no config, every reviewer (task, phase, handoff, final) applies a built-in coding-standards document.
- A user can replace or extend the default once, for every project. A project can replace or extend whatever it
  inherits.
- One command prints the standards a run will use and where each part came from, and writes the default out as a file to
  edit.
- The standards are the same every round, so they ride in the cached system text `converge-review-loop` adds.

Non-goals:

- Repo-specific review rules. `review-and-security-docs` gives those a `REVIEW.md`. This change makes them stack on top
  of the standards instead of replacing them.
- Changing the verdict format or the category order.
- Standards for the worker. Workers keep following the design.

## Decision

Embed a coding-standards document in the binary, based on the one this repo's reviews use today. Make it the base layer
of a **review standards** stack that each config layer can replace or extend.

```mermaid
flowchart LR
  subgraph Before
    B0[no default] --> BR[reviewer]
    B1[user review_context] -->|or| BR
    B2[project review_context] -->|replaces| B1
  end
  subgraph After
    A0[built-in standards]:::new --> A1[user: replace or extend]:::new
    A1 --> A2[project: replace or extend]:::new
    A2 --> A3[REVIEW.md rules, when present]
    A3 --> AR[reviewer system text]
  end
  classDef new stroke-width:3px
```

- **Default.** The binary ships the standards document as an embedded template, the way it ships reviewer prompts today.
  A run with no config uses it.
- **Override.** The user config and the project config can each say whether their files replace what they inherit or add
  to it. Today's `review_context` keeps working as a replacing layer, so existing setups don't change.
- **Inspect and copy.** One command shows the stack a run will use, layer by layer, and can write the built-in document
  out as a starting point for a user or project file.
- **Placement.** The stack goes in the stable system text that `converge-review-loop` adds, so it is cached once and
  read cheaply every round. Until that lands, it goes where the standards go today.

**Why this way.**

- A config default that points at a file path needs a file on every machine, which is today's problem.
- Putting the standards in `AGENTS.md` mixes review rules into instructions every agent reads, and they would differ per
  repo.
- Keeping the standards in the skills repo means good-vibes can't version them with the prompts that use them.

**Why `medium` complexity.** It adds a layered stack with replace and extend across three config layers, fits it between
the existing `review_context` and the proposed `REVIEW.md`, and must keep old configs working.

**Why `medium` risk.** Every reviewer prompt changes for every user, so review behavior shifts on upgrade. Prompt golden
tests and the inspect command make the change visible, and a user can restore the old behavior with one config line.
