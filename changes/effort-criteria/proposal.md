---
slug: effort-criteria
status: implementing
created: "2026-11-07"
accepted_by:
    - Adam
accepted_at: "2026-11-07T16:43:47Z"
effort: easy
---

# Ground effort ratings in agent reasoning and context needs

## Context

Proposals, designs, and phases carry an `effort` rating (`easy`, `medium`, or `hard`) that `implement` maps to agent
profiles to pick worker and reviewer models. Today the `propose` and `design` skills only say "Rate how hard the change
is, not how long it takes," and give no rubric.

Without explicit criteria, agents justify ratings by counting files, commands, or lines of code ("touches four
packages," "two new commands"). Volume is the wrong signal for model routing: a mechanical rename across ten files needs
a fast, cheap model, while a subtle state-machine or concurrency change in one function needs a frontier model.

```mermaid
flowchart LR
  Agent[Agent writing proposal or design] -->|guesses from volume or file count| Rating["effort: easy | medium | hard"]
  Rating -->|implement.effort| Profile[Worker & reviewer models]
  Profile -.->|wrong tier for cognitive load| Mismatch[Overpays on boilerplate or underpowers tricky logic]
```

## Goals and non-goals

**Why now:** effort-based model selection is already wired into orchestrated runs, so vague ratings directly misroute
workers and reviewers.

**Success looks like:**

- The `propose` skill, `design` skill, scaffold templates, and lifecycle docs define `easy`, `medium`, and `hard` by the
  reasoning depth and context breadth needed to understand, write, and review the change:
  - `easy`: local, well-specified changes following existing patterns, with narrow context and straightforward
    verification.
  - `medium`: cross-module coordination, moderate state or interface design, where the agent must hold several seams in
    context and weigh trade-offs.
  - `hard`: ambiguous requirements, subtle invariants, concurrency, security, or architectural redesign where deep
    reasoning and broad codebase context are required to avoid hidden bugs.
- Every rating justification in a proposal's `Decision` or a design's `Effort: <level> (<reason>)` line explains the
  reasoning and context demands rather than human hours or diff size.

**Non-goals:**

- Changing the three level names (`easy`, `medium`, `hard`) or the config schema for `implement.effort`.
- Enforcing the prose of a rating reason in `good-vibes check` beyond requiring a valid level.

## Decision

```mermaid
flowchart LR
  subgraph Before
    S1[Skills & docs] -->|vague: how hard, not how long| A1[Agent]
    A1 -->|rates by diff size or file count| R1[Effort rating]
  end
```

```mermaid
flowchart LR
  subgraph After
    S2["Skills, templates & docs (changed)"] -->|rubric: reasoning depth & context breadth| A2[Agent]
    A2 -->|rates by model intelligence & context needed| R2[Effort rating]
    R2 --> M2[Right-sized worker & reviewer models]
  end
```

Define an explicit rubric in the embedded `propose` and `design` skills, the scaffold comments, and the change-lifecycle
documentation that ties `easy`, `medium`, and `hard` to the model intelligence and context window required to execute
and review the work, explicitly ruling out time estimates and line or file counts.

This beats adding new rating dimensions (such as separate context and reasoning scores) because a single three-tier
scale maps cleanly to `[implement.effort]` profiles once the criteria are explicit. Effort is `easy` because the change
updates only skill instructions, template comments, and docs within an existing structure, requiring minimal context and
no new control flow.
