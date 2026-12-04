---
slug: first-change-tutorial
status: designed
created: "2026-12-01"
accepted_by:
    - adam
accepted_at: "2026-12-01T23:01:23Z"
depends_on:
    - trial-mode
    - adopt-existing-repo
    - build-version
    - uninstall
area: docs
amends:
    - readme
complexity: low
risk: low
---

# A ten-minute first change

## Context

The README leads with the philosophy, a comparison table, and eight advanced features (rating-based routing, parallel
teams, Herdr, review analysis) before the quickstart. The getting-started guide is complete but dense: one numbered step
mixes init, skills, Claude links, site starters, and hooks. Nothing walks a new person through one small change in their
own repo and lets them see the payoff, an ADR that says why the change happened.

A teammate deciding whether to keep good-vibes needs one good first run, not the full feature list.

```mermaid
flowchart LR
  README[README: philosophy, table, 8 features] --> QS[quickstart: 6 commands]
  QS --> GS[getting started: dense reference]
  GS -.->|no guided path| FIRST[first real change]
```

## Goals and non-goals

**Why now:** this is the first page teammates will read, and it depends on trial mode and the adoption fixes landing.

**Success looks like:**

- A tutorial takes a person from install to a closed ADR in about ten minutes, in their own repo, in trial mode. It uses
  one interactive agent session and never mentions orchestration or Herdr.
- It ends with "keep it" (promote and init) and "drop it" (uninstall) steps.
- The README orients first: what it is, who it is for and who should skip it, install, and a link to the tutorial. The
  feature list and comparison move below the quickstart or into docs.
- An "is this for you?" section says what the flow costs in time, which agents it supports, and when to skip it.

**Non-goals:**

- Rewriting the concept or reference docs.
- Video or a docs site redesign.

## Decision

```mermaid
flowchart LR
  subgraph After
    README[README: what, who, install]:::new --> TUT[tutorial: one change in trial mode]:::new
    TUT --> KEEP[keep: promote and init]
    TUT --> DROP[drop: uninstall]
    README --> MORE[features and comparison, lower down]
  end
  classDef new stroke-width:3px
```

Write a tutorial doc that runs one change end to end in trial mode, and restructure the README so it leads to it. This
amends `readme` because it changes the project's top-level overview and quickstart.

**Why this way.** A short guided success convinces more people than a complete reference. Trimming the getting-started
guide instead would still leave no single path, and it serves people who have already decided to adopt.

**Why `low` complexity.** It is writing and reordering, with the commands already built by its dependencies.

**Why `low` risk.** It changes only docs, and `docs lint` and a run through the tutorial in a scratch repo check it.
