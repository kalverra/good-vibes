---
slug: doc-review
status: designed
created: "2026-11-13"
accepted_by:
    - adam
accepted_at: "2026-11-15T10:44:47Z"
complexity: medium
risk: medium
---

# Have agents review proposals and designs before people do

## Context

Agents review code in every orchestrated run. Nobody but people review the documents that drive those runs. `check`
catches structure: front matter, the TODO grammar, bad `depends_on` entries. It cannot tell whether a proposal overlaps
an open change, ignores an ADR, or skips the obvious alternative. It also cannot tell whether a design names functions
that do not exist, has tasks too big for one turn, or rates the effort wrong.

So those problems reach people. Working alone, there is no second reader at all. On a team, reviewers spend their time
on cheap catches instead of the questions only they can answer: is this worth building, is it ours to build.

```mermaid
flowchart LR
  W[agent writes doc] --> C[check: structure only]
  C --> H[people review<br/>everything]
  H --> I[implement]
  I --> R[agent reviewers<br/>code only]
```

## Goals and non-goals

**Why now:** proposals and designs are becoming the main shared step (see `design-accept` and `review-prs`). The
cheapest place to catch a bad plan is before a person reads it.

**Success looks like:**

- One command runs agent reviewers over a proposal or a design and writes their findings next to the change.
- A proposal review checks scope, overlap with open changes and ADRs, the alternatives, and the effort rating.
- A design review checks the design against the actual code, the size and order of TODO tasks, the parallel groups, and
  what the docs will need.
- Reviewers, models, and prompts come from config, the same way run reviewers do, and prompts can be overridden per
  project.
- The `propose` and `design` skills can run it before handing a document to a person, and fix what it finds.
- Findings are advice. They never block `accept`.

**Non-goals:**

- Replacing human acceptance.
- Posting findings anywhere outside the repo. `review-prs` can post them to GitHub.
- Reviewing close-outs or living docs.
- A rewrite loop that keeps editing the document until reviewers approve. One pass, then a person or the authoring agent
  decides.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BW[doc written] --> BC[check] --> BH[people]
  end
  subgraph After
    AW[doc written] --> AC[check]
    AC --> AR[agent doc review<br/>per stage]:::new
    AR --> AF[findings file]:::new
    AF --> AH[people review<br/>what's left]
  end
  classDef new stroke-width:3px
```

Add a document review step that reuses the run's reviewer machinery: the same harness adapters, model selection, and
prompt templates, with new prompts for the proposal and design stages. It runs in the main checkout, reads the change
folder plus the code and docs it needs, and writes a findings file into the change folder that people and the authoring
agent read.

**Why this way.** Reusing the run's reviewers keeps one place to configure agents and models. A review written only into
the skills would depend on the authoring agent remembering to do it, and would review its own work. A separate reviewer
model gives an independent read, as the code review does.

**Why `medium`.** It adds a new caller of the reviewer and harness seams outside a run, with its own prompts, config,
and output, and threads it into two skills. The patterns exist; the care is in keeping it independent of run state.
