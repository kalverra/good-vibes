---
slug: default-review-standards
status: implementing
created: "2026-12-05"
summary: Ship coding standards in the binary as every reviewer's default, let a user or project replace or extend them, and add the repo's root and nested REVIEW.md rules on top.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T19:12:55Z"
area: review
amends:
    - architecture
    - readme
complexity: medium
risk: medium
---

# Ship default review standards and read REVIEW.md files

## Context

A reviewer gets standards only when someone configures `implement.review_context`, which is empty by default. A fresh
install sends reviewers no rules at all, only the category order in the prompt. This repo's reviews are good because one
person's user config points at a coding-standards file in a separate skills repo. A teammate, CI, or a new machine
without that file gets weaker reviews, and nothing tells them so.

The `hold-blocked-turns` run (2026-12-05) also showed the setup failing silently. Six of its nine final rounds ran
without the standards, because the slim resume prompt drops them. `converge-review-loop` fixes that case. But the
standards still live outside the product, so good-vibes can't ship, test, or improve its own review quality.

The layering is also awkward. A project's `review_context` replaces the user's list instead of adding to it, so a
project that wants one extra rule must copy the user's whole file.

A repo also has no place for its own review rules: what counts as severe here, what to skip, what to always check. Other
review tools already read a root `REVIEW.md` for this
([Claude Code Review](https://code.claude.com/docs/en/code-review-customize),
[Qodo](https://docs.qodo.ai/governance/use-review-md), [Kilo](https://kilo.ai/docs/automate/code-reviews/overview)).
Large repos need rules that apply to one part of the tree, such as "every query here filters by tenant" for one package.
They put those in nested files beside the code, the way `AGENTS.md` nests. The `review-and-security-docs` proposal
planned a root `REVIEW.md`. This change takes over that half, adds nested files, and leaves that proposal with
`SECURITY.md`.

```mermaid
flowchart LR
  NONE[fresh install] -->|nothing| R[reviewer]
  USER[user config: path to an outside file] -->|review_context| R
  PROJ[project review_context] -.->|replaces the user's list| USER
  REPO[repo's own review rules] -.->|no home| R
```

## Goals and non-goals

Goals:

- With no config, every reviewer (task, phase, handoff, final) applies a built-in coding-standards document.
- A user can replace or extend the default once, for every project. A project can replace or extend whatever it
  inherits.
- A root `REVIEW.md` adds repo-wide rules to every review, on top of the standards.
- A `REVIEW.md` in a subfolder adds rules for the files under that folder. A reviewer gets it only when the diff it
  reviews touches that folder.
- A worker can't weaken the review it is under: a run reads every `REVIEW.md` from its base, not from its own worktree.
- One command prints what a review will apply, for a given set of paths, and where each part came from. It can also
  write the built-in standards out as a file to edit.
- `init` scaffolds a short starter root `REVIEW.md`.

Non-goals:

- `SECURITY.md` and the security model. `review-and-security-docs` keeps that.
- Suggesting `REVIEW.md` rules from review history. `review-doc-suggestions` does that, and now depends on this change.
- Changing the verdict format or the category order.
- Standards for the worker. Workers keep following the design.

## Decision

Ship a coding-standards document in the binary, based on the one this repo's reviews use today. Make it the base of a
**review standards** stack that each config layer can replace or extend. Stack the repo's `REVIEW.md` rules on top: the
root file always, and nested files for the paths the diff touches.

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
    A2 --> A3[root REVIEW.md]:::new
    A3 --> A4[nested REVIEW.md for touched folders]:::new
    A4 --> AR[reviewer]
  end
  classDef new stroke-width:3px
```

- **Default.** The binary ships the standards as an embedded template, the way it ships reviewer prompts today. A run
  with no config uses it.
- **Override.** The user config and the project config can each say whether their files replace what they inherit or add
  to it. Today's `review_context` keeps working as a replacing layer, so existing setups don't change.
- **`REVIEW.md` files.** The root file applies to every review. A nested file applies when the diff under review touches
  a file in its folder or below. Files apply from the root down, so the most specific rules come last. The run reads
  them from its base when it starts, so edits inside the run take effect only after they land.
- **Inspect and copy.** One command shows the stack for a set of paths, layer by layer, and can write the built-in
  standards out as a starting point.
- **Placement.** The standards and the root `REVIEW.md` are the same every round, so they go in the cached system text
  `converge-review-loop` adds. Nested files depend on the diff, so they go in the turn's prompt beside it.

**Why this way.**

- A config default that points at a file path needs a file on every machine, which is today's problem.
- Putting review rules in `AGENTS.md` mixes them into instructions every agent reads. A separate `REVIEW.md` is the name
  other review tools already read.
- Sending every nested file to every review wastes context on rules for code the diff never touched.
- Reading `REVIEW.md` from the worktree would let a worker edit the rules that judge its own work.

**Why `medium` complexity.** It adds a layered stack with replace and extend across three config layers, picks nested
files by the diff of each review scope, and reads them from the base tree while keeping old configs working.

**Why `medium` risk.** Every reviewer prompt changes for every user, so review behavior shifts on upgrade. Prompt golden
tests and the inspect command make the change visible, and one config line restores the old behavior.

**Why amend `architecture` and `readme`.** The architecture doc's review-input flow gains the standards stack and the
`REVIEW.md` layers. The README's list of files `init` scaffolds gains `REVIEW.md`.
