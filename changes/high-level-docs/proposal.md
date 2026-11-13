---
slug: high-level-docs
status: implementing
created: "2026-11-13"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-13T18:33:40Z"
effort: medium
amends: [architecture, glossary]
---

# Add guarded architecture and glossary docs

## Context

A project managed by good-vibes has no single page that shows the whole system, and no single page that fixes what its
words mean. `llms.txt` lists docs, not parts or terms. Concept docs each explain one area; in this repo
`orchestrated-runs.md` alone runs over 1,000 lines. An agent writing a proposal or design rebuilds the system's shape
from many docs and the code, and it often misses invariants that hold across packages, such as "only implement ticks
checkboxes."

Words drift the same way. This repo uses "run," "lane," "phase," "round," "turn," "gate," and "verify" with exact
meanings, but they live only in code and scattered prose. An agent that reads "review" as "the final review" when the
author meant "a task review" writes a wrong design that reads fine. Matt Pocock's skills fix this with a `GLOSSARY.md`
of domain terms that agents read first and grow as new terms appear.

Nothing protects either kind of page. Any phase can rewrite any doc, so the pages that should change least have no more
protection than a guide.

```mermaid
flowchart LR
  A[agent starts proposal or design] --> M[llms.txt: a list of docs]
  M --> C1[concept doc]
  M --> C2[concept doc]
  A --> K[read code to infer<br/>the shape and the words]
```

## Goals and non-goals

**Why now:** proposals and designs are becoming the main shared step, and agents write most of them. A wrong picture of
the system or a misread term at that step costs a whole run.

**Success looks like:**

- `init` gives every project two high-level docs at the repo root:
  - an architecture doc that shows more than it tells. Mermaid diagrams carry each section (overview, code map,
    invariants, cross-cutting concerns), and prose covers only what a diagram cannot say. The shape follows
    rust-analyzer's `ARCHITECTURE.md`, drawn instead of written;
  - a glossary of domain terms, one entry per term, with a definition and the words to avoid.
- The skills read both before anything else, and `llms.txt` lists them first.
- Each doc has a bar that fits it:
  - **Architecture:** any edit needs an accepted proposal that declares it.
  - **Glossary:** adding a term is free, so the glossary grows as terms are coined. Changing or removing an existing
    term needs an accepted proposal that declares it, because a new meaning silently changes every doc that uses it.
- `check` and the final gate enforce both bars.
- This repo gets its own architecture doc and glossary.

**Non-goals:**

- Generating either doc from code. Their value is judgment.
- Replacing concept docs. The architecture doc names parts and invariants and links down to concepts.
- Linting other docs for words the glossary says to avoid. That could follow once the glossary exists.
- Guarding other docs, or blocking direct human commits. A person who edits outside the flow has made that decision.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BA[agent] --> BL[llms.txt] --> BC[concept docs]
    BW[any change] -->|edits freely| BD[any doc]
  end
  subgraph After
    AA[agent] --> AR[architecture doc]:::new
    AA --> AG[glossary]:::new
    AR --> AL[llms.txt] --> AC[concept docs]
    AP[accepted proposal<br/>declares amends]:::new --> K{check and<br/>final gate}:::new
    K -->|any edit| AR
    K -->|change or remove a term| AG
    AW[any change] -->|add a term| AG
  end
  classDef new stroke-width:3px
```

Treat high-level docs as one feature with per-doc settings: a path, required shape, and a guard level. Proposals gain a
list that names the high-level docs they amend. Acceptance is the person's decision, so that list becomes the gate:
`check` fails a working-tree edit no accepted change declares, and the final gate fails a run whose diff makes one
without its own proposal declaring it. The architecture guard covers the whole file. The glossary guard compares entries
and covers only changed or removed terms.

**Why this way.** One feature with two guard levels keeps a single mechanism instead of two special cases, and leaves
room for a project to add its own high-level doc. Keying the guard to the accepted proposal reuses the decision a person
already makes, instead of code owners, which only some hosts support. Guarding the whole glossary would kill the habit
that makes it useful, adding terms as they appear; guarding nothing would let one change quietly redefine a word every
doc depends on.

**Why `medium`.** It threads one concept through config, init, the docs scan and index, `check`, the proposal schema,
and the final gate, and the glossary guard must diff entries correctly in both session and orchestrated flows.
