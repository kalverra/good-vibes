---
slug: unfilled-change-files
status: implementing
created: "2026-12-04"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-04T15:46:57Z"
area: changes
amends:
    - architecture
    - readme
complexity: low
risk: low
---

# Stop an unfilled proposal or design from moving forward

## Context

`propose` and `design` scaffold files whose sections hold only guidance comments, and whose TODO holds a starter phase.
Nothing checks that anyone replaced them. In a scratch repo, a change with both files untouched went all the way:

1. `check <slug>` passed with an empty proposal.
2. `accept` recorded sign-off on it.
3. `design` marked it `designed` with the TODO still reading "Name the first phase / Describe the first task".
4. `implement --style orchestrated --print` planned a paid agent run against it.

A newcomer trying the flow hits this first, and it looks like the tool checks nothing. Lens sections already fail
`check` when they hold only a comment; the core sections do not. The `Next:` line after `propose` also prints a literal
`<slug>` instead of the change's slug.

```mermaid
flowchart LR
  P[propose: template] -->|check passes| A[accept]
  A --> D[design: template]
  D -->|marked designed| I[implement plans a run]
```

## Goals and non-goals

**Why now:** the team release invites people to try one change, and an empty change that sails through is the first
thing they would see.

**Success looks like:**

- `check` reports an error for any core proposal or design section that is still comment-only, and for a TODO that still
  holds the starter phase or task.
- `accept` refuses a proposal with unfilled sections, so a person never signs off on a blank page.
- `design` refuses to mark a change `designed` while its design is unfilled, and names the sections to fill.
- `implement` refuses an unfilled change through the same rule, with no extra code path.
- The `Next:` line after `propose` names the real slug.

**Non-goals:**

- Judging whether filled text is any good. That is the reviewer's and the person's job.
- Changing the templates or their guidance comments.

## Decision

Treat every core section of the change files the way lens sections are already treated: a section that holds only its
guidance comment, or a TODO that still matches the starter phase, is unfilled. `check` reports it, and `accept`,
`design`, and `implement` refuse to advance past it.

```mermaid
flowchart LR
  subgraph Before
    B1[template proposal] -->|passes| B2[accept, design, implement]
  end
  subgraph After
    A1[template proposal] --> A2{unfilled?}:::new
    A2 -->|yes: name the sections| A3[check fails, accept/design/implement refuse]:::new
    A2 -->|no| A4[accept, design, implement]
  end
  classDef new stroke-width:3px
```

**Why this way.** The lens rule already defines "unfilled" and is tested, so this widens one rule rather than adding a
second. Comparing the whole file to the template would miss a half-filled file. A minimum word count would reject a
short but real section and pass filler.

**Why `low` complexity.** It extends an existing, local rule to more sections and calls it from three commands that
already run `check`-style validation; no state or cross-package invariant changes.

**Why `low` risk.** A false positive blocks a command with a message naming the section, and unit tests on scaffolded
and filled fixtures cover both sides. Every active change in this repo is already filled, so `check` stays green here.
