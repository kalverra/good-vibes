---
slug: doc-principles
status: implementing
created: "2026-11-16"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-17T02:11:46Z"
depends_on:
    - tested-examples
effort: medium
---

# Lint docs against the principles they should follow

## Context

good-vibes has rules for how a doc is shaped: front matter, required sections, a diagram in each architecture section.
It has no stated view on what a doc is *for*. So docs grow into retellings of the code, and nothing pushes back:

- `orchestrated-runs` is 1,126 lines with about 700 code spans. `config` is 741 lines with 16 TOML blocks. A reader
  looking for the idea wades through the mechanics, and every mechanic is one more line that can drift.
- Hand-written tables still list facts the code owns. Generated regions exist, but only where someone thought to add
  one.
- 80 of the 98 entries in `docs/llms.txt` are ADRs, so the map an agent reads first is mostly history. Older ADR
  summaries are broken: `fast-test-suites` has a whole Mermaid block as its summary. The bug that wrote them is fixed;
  the summaries are not, and nothing reports them.

Five principles should hold for every doc good-vibes manages:

1. Docs explain what the code cannot: concepts, guides, the why.
2. Anything that can be generated is generated.
3. Docs hold little code, and the code they hold is tested.
4. Docs stay true as the code changes.
5. A person or agent finds a concept or term fast.

Some of each can be checked by code. The rest is judgment, and today both halves live only in people's heads.

```mermaid
flowchart LR
  W[agent writes doc] --> L[lint: front matter, sections, names]
  L --> D[doc grows with no limit]
  D --> M[map mostly ADRs]
```

## Goals and non-goals

**Why now:** generated regions and the name check just landed, so the tools behind principles 2 and 4 exist. Writing the
principles down now tells agents when to reach for them.

**Success looks like:**

- The living-docs concept and the `docs` skill state the five principles, and mark which parts code checks and which
  parts the writer must judge.
- Each doc type can set budgets: maximum lines, maximum code spans per 100 lines, and which fence languages it allows.
  Lint reports a doc over budget at the usual changed/existing levels. Defaults keep concept docs to diagrams and short
  prose.
- Lint reports a hand-written table whose first column is all names from one configured vocabulary, and says to make it
  a generated region.
- Lint reports a summary that is not one plain sentence: no code fence, no line break, under a length cap.
- The docs map lists living docs on their own. ADRs go to a separate map that the main one links to.
- This repo's docs pass at the new defaults, or carry a recorded budget override with a reason.

**Non-goals:**

- Choosing which docs to re-check after a change. That is `doc-coverage`.
- Testing the code samples that remain. That is `tested-examples`.
- A prose style linter such as Vale. Word choice stays with the writer and the glossary.
- Rewriting `orchestrated-runs` or `config` beyond what the budgets require. A budget override with a reason is fine.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BW[doc] --> BL[lint: shape only]
    BL --> BM[one map, mostly ADRs]
  end
  subgraph After
    AP[five principles<br/>in concept doc and skill]:::new --> AW[doc]
    AW --> AL[lint: shape]
    AB[type budgets<br/>lines, spans, fences]:::new --> AL
    AG[should-be-generated table]:::new --> AL
    AS[one-sentence summary]:::new --> AL
    AL --> AM[living-docs map]
    AL --> AD[ADR map]:::new
  end
  classDef new stroke-width:3px
```

Write the principles down once, in the concept doc and the skill, and back each one with the cheapest check that catches
its common failure. Size and code density stand in for "explains what the code cannot". A table full of vocabulary names
stands in for "should be generated". A plain-sentence summary and a map without ADRs make things easy to find. What no
number can judge, such as whether a paragraph is a concept or a retelling, stays in the skill and in `doc-review`.

**Why this way.** Budgets are crude, but they are cheap, deterministic, and set per type, and a crude limit that holds
beats a fine rule nobody applies. An LLM pass over every doc for "too much code" would cost turns on every change and
give a different answer each time. A prose linter checks style, not purpose. Splitting ADRs out keeps the map an agent
reads first about the system as it is, which is what the map is for.

**Why `medium`.** It extends doc type config and lint with several small rules, splits the index, and needs judgment to
pick defaults that flag real bloat without failing every existing doc.
