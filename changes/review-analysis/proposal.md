---
slug: review-analysis
status: implementing
created: "2026-11-16"
accepted_by:
    - adam
accepted_at: "2026-11-16T21:53:45Z"
depends_on:
    - skill-prefix
amends:
    - readme
complexity: medium
risk: low
---

# Find recurring review issues across runs

## Context

Every `implement` run keeps its reviews. Each reviewer verdict is saved in the run folder with its findings, and a
rejection sends the worker back for another round. A repo with dozens of runs holds hundreds of these findings.

Nobody reads them together. Each run is judged alone, so a reviewer can flag the same mistake in run after run: a missed
error check, a test that skips the failure path, a doc that was not updated. Every catch costs a round, which costs
tokens and time. The fix is often a lint rule, a verify check, a line in `AGENTS.md`, a repo lens, or a better prompt,
but nobody sees the pattern, so nobody writes the rule.

```mermaid
flowchart LR
  R1[run 1] --> F1[reviews: findings]
  R2[run 2] --> F2[reviews: findings]
  R3[run N] --> F3[reviews: findings]
  F1 --> X[read once, then forgotten]
  F2 --> X
  F3 --> X
```

## Goals and non-goals

**Why now:** the run folders are already a record of what reviewers catch, and the binary already assembles them in one
read model. The data exists and only the reading is missing. Each repeated finding that becomes a rule removes a round
from every later run.

**Success looks like:**

- A `/gv-analyze` skill reads the review history of a repo's runs and groups findings into recurring themes, with
  counts, the runs they came from, and a few quotes as evidence.
- For each theme it suggests the cheapest way to stop it: a lint rule, a new or tighter verify check, a test helper, a
  line in the project's agent instructions, a repo lens with short guidance, or a reviewer or worker prompt change. It
  says why it picked that one.
- The output is advice in a file a person reads. The skill changes nothing else.
- A theme seen once is not a pattern. The skill ranks by how often and how recently a finding recurs, and says so when
  the history is too thin to conclude anything.
- A lens is suggested only when a theme recurs across different changes and no configured lens already covers it,
  because a lens gates every later change in its stage. The skill names the stages and drafts the guidance.

**Non-goals:**

- Writing or applying the lint rules. A person or a normal change does that.
- Running automatically after each run or blocking a run.
- Judging worker or reviewer quality, or comparing models.
- Reading anything outside the repo's own run history.

## Decision

The binary gathers the facts and the agent reasons over them. Collecting findings from run folders is a deterministic
read, so code does it. Grouping similar findings and picking a fix is ambiguous judgment, so the skill does it.

```mermaid
flowchart LR
  subgraph Before
    BR[run folders] --> BN[no one reads across runs]
  end
  subgraph After
    AR[run folders] -->|binary: one read of all findings| AD[findings digest]
    AD -->|/gv-analyze| AG[agent groups themes]
    AG --> AO[report: themes and suggested guards]
    AO --> AP[person decides]
  end
```

A new read command in the binary builds the digest from the existing run read model, so the skill never walks run
folders itself. The `gv-analyze` skill, named with the prefix from `skill-prefix`, tells the agent to read the digest,
cluster findings, check what lint and verify rules and lenses the repo already has so it does not suggest a guard that
exists, and write the report.

This beats having the agent read run folders directly, which wastes context on logs and gets different answers each
time. It also beats a fixed keyword classifier in code, which would miss themes it was not written to expect. The digest
is a deterministic input; the clustering is where a model earns its cost.

The `effort` is `medium`: it adds a read seam over the run read model and a skill whose output quality depends on prompt
design, but it holds no state machine and writes no run records. This change adds a skill and a read command and does
not alter any module's responsibility or invariant, so it amends no high-level doc. The glossary gains no new term that
redefines an existing one.
