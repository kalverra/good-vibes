---
id: adr-effort-criteria
title: Ground effort ratings in agent reasoning and context needs
type: decision
summary: '```mermaid flowchart LR subgraph Before S1[Skills & docs] -->|vague: how hard, not how long| A1[Agent] A1 -->|rates by diff size or file count| R1[Effort rating] end ``` ```mermaid flowchart LR subgraph After S2["Skills, templates & docs (changed)"] -->|rubric: reasoning depth & context breadth| A2[Agent] A2 -->|rates by model intelligence & context needed| R2[Effort rating] R2 --> M2[Right-sized worker & reviewer models] end ``` Define an explicit rubric in the embedded `propose` and `design` skills, the scaffold comments, and the change-lifecycle documentation that ties `easy`, `medium`, and `hard` to the model intelligence and context window required to execute and review the work, explicitly ruling out time estimates and line or file counts.'
last_verified: "2026-11-07"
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

## Consequences

Agents now rate changes and phases by the reasoning depth and context breadth the work needs, so `implement.effort`
routes work to models that can hold it. A mechanical rename across many files no longer reads as `hard`, and a small
concurrency fix no longer reads as `easy`. Ratings still come from prose judgment, so nothing enforces them at check
time.

The rubric now lives in six copies: the `propose` and `design` skills, their goldens, this repo's skill copies, and two
docs pages. Keeping them worded the same is manual work, and they already differ slightly.

Would revisit: a single source for the rubric, or a check that catches drift between copies, if the wording starts to
diverge in a way that changes routing.

## Alternatives considered

- **Separate context and reasoning scores.** Rejected because the existing `[implement.effort]` profiles take one
  three-tier level; a second dimension would need a new config schema and a mapping rule for every pair.
- **Validate the wording of a rating reason in `good-vibes check`.** Rejected as a non-goal. Prose is too varied to
  check cheaply, and the rating already has to pass the level check.

## Implementation notes

- The design's verification step asks for the repo skill copies to match the embedded templates. That cannot pass as
  written: `.agents/skills/propose/SKILL.md` already carried `depends_on` guidance from an earlier change. The drift was
  left in place and the rubric text itself is identical in both copies.
- The change's own effort reasons still use the old file-class framing the new rubric rules out. They were merged before
  the nit was fixed and are dropped with this folder, so the ADR is the only place that framing survives.
- The `design` skill lets a phase carry its own `Effort:` line when its cognitive load differs from the whole design.
  That is the intended escape hatch for one hard phase inside an otherwise medium change.
- Docs were updated in the change: `docs/concepts/change-lifecycle.md#effort-ratings` and
  `docs/concepts/orchestrated-runs.md` now carry the rubric and reasoning-based examples.

## Follow-ups

- Reconcile `.agents/skills/propose/SKILL.md` with `internal/templates/files/skills/propose/SKILL.md`. The repo copy
  documents `depends_on` in its steps and rules and the embedded template does not, so decide which copy is right and
  sync the other, then drop the "copies match" verification step from future designs or make it real.
- Align stale difficulty framing outside the files this change touched: the `Effort` comment in
  `internal/change/effort.go`, the "difficulty" wording in `docs/guides/getting-started.md`, and volume-based fixture
  reasons in `internal/runview/testdata/` and `internal/cli/implement_test.go`.
- Pick one authoritative wording for the rubric across the two skills and two docs pages, or add a check that fails when
  they diverge. Today `design` says "one or a few files" where `propose` says "a few files", and `design` omits the
  model-tier sentence the other copies carry.
