---
slug: trim-high-level-docs
status: implementing
created: "2026-12-09"
summary: Cut the glossary to words a reader meets outside the code and shrink the architecture prose to what its diagrams cannot say.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-09T16:25:17Z"
depends_on:
    - architecture-prose-budget
area: docs
amends:
    - glossary
    - architecture
complexity: low
risk: low
---

# Trim the glossary and architecture to what planners need

## Context

A sweep of the living docs on 2026-12-09 cut the concept and guide docs by about half: the Herdr guide went from 6,989
to 1,907 words, and `implement-sessions` from 2,992 to 1,217. It skipped the two high-level docs a planner reads first,
because the guard blocks any edit to them without an accepted change that lists them in `amends`. That is step 8 of the
`gv-docs-prune` skill, left undone. Both docs have the bloat [concise docs](../../docs/decisions/docs/concise-docs.md)
set out to stop.

`GLOSSARY.md` has 99 terms and 4,786 words, nearly twice the README and `ARCHITECTURE.md` together (2,482). Two problems
drive that:

- **Long definitions.** The average term runs 45 words, and 24 run past 60. Many retell code: lock rules, hash
  normalization, file layouts, and config fallbacks that a concept doc or a code comment already owns.
- **Code-only terms.** Twelve terms name something no reader meets outside the code: no living doc or skill uses the
  word, nothing links to it, and no command prints it. Turn guard, May-touch policy, Whole-run test, Failure
  fingerprint, Checkpoint kind, Materialize, Time ledger, Usage rollup, Run policy, Phase state, In-flight, and Review
  plan each name a Go type or function, and most of those already carry a doc comment saying the same thing.

`ARCHITECTURE.md` is meant to be a map, with prose adding only what a diagram cannot. Its prose runs 907 words. Entry
and flow alone holds 202, mostly a list of package jobs the diagram above it already labels. The Orchestration, Lenses,
and Herdr sections retell run internals and the Herdr guide. The prose cap, 25 lines a top-level section, was raised to
fit the doc rather than the doc cut to fit it: Code map counts 25 lines and Cross-cutting concerns 23, because the count
includes every subsection heading and comment.

The cost falls on planners. The planning skills tell them to read both files first, before every proposal and design, so
each retold paragraph costs context on every read and buries the words that matter.

```mermaid
flowchart LR
  PLAN[planner] -->|reads first| GLOSS[glossary: 99 terms, 4,786 words]
  PLAN -->|reads first| ARCH[architecture: 907 words of prose]
  GLOSS --> HELP[12 code-only terms, long code retellings]
  ARCH --> DUP[prose repeats diagrams and guides]
```

## Goals and non-goals

**Why now:** The concept and guide docs were just cut, so these two are now the largest hand-written files every planner
must read in full. The prune skill already names this step, and only the guard kept the sweep from taking it.

**Success looks like:**

- A glossary term stays only if a reader meets it outside the code: a living doc or skill uses it by name, a doc or ADR
  links to its anchor, or a person sees it in command output, config, or a file they edit. The twelve terms above fail
  that test and go. Every other term stays.
- Every remaining definition is at most three sentences, plus its `_Avoid:_` line. Mechanics that a concept, reference
  doc, or code comment owns are linked or dropped, not retold.
- `GLOSSARY.md` falls under 3,000 words, from 4,786.
- `ARCHITECTURE.md` prose falls under 550 words, from 907, and no heading holds more than 10 prose lines, counted per
  heading as [architecture-prose-budget](../../docs/decisions/docs/architecture-prose-budget.md) makes lint count them.
  This repo's config sets the cap to 10 so it holds the trim.
- Each cut term's fact lives in a code comment beside its code, which mostly means checking that the existing comment
  says it.
- No link points at a removed anchor, and `good-vibes check` passes.

**Non-goals:**

- Changing what any surviving term means. This shortens and removes. It does not redefine.
- Editing `README.md`, ADRs, or the generated references. An ADR that links a glossary anchor keeps that term, so no ADR
  link breaks.
- Changing guard rules, the glossary template, or any doc budget other than this repo's architecture prose cap.
- Moving removed facts into new docs. A fact a reader needs goes to the doc or code comment that owns it, and the rest
  is dropped.
- Changing code behavior. Code edits are comments only.

## Decision

Cut in place, in one change, using a test that can be checked term by term.

```mermaid
flowchart LR
  subgraph Before
    G1[glossary: 99 terms, 4,786 words]
    A1[architecture: 907 prose words, 25-line cap]
  end
  subgraph After
    G2[glossary: 87 terms, under 3,000 words]
    A2[architecture: under 550 prose words, 10-line cap]
  end
  G1 -->|drop 12 code-only terms, cap definitions at 3 sentences| G2
  A1 -->|cut restated prose, link to guides| A2
```

The keep test asks whether a reader meets the word anywhere but the code. That is the reader test the prune skill names,
made concrete: a planner who never sees a word needs no entry for it. A term the docs use still gets a short definition,
even if it is also a Go type, because a planner reading those docs needs it.

This beats two alternatives:

- **A lint rule that caps glossary size or flags code names.** It cannot tell a domain word from a struct name. Run and
  Phase are both.
- **Moving run-internals terms to a separate reference glossary.** It keeps every word the docs use, but most of the
  savings come from shorter definitions, not fewer terms. A second glossary adds a file to keep in sync and a place for
  long definitions to grow back.

The `glossary` amendment covers removing twelve terms and shortening the rest. The `architecture` amendment is needed
because the guard blocks any edit to that file, though no module's responsibility, invariant, or cross-cutting concern
changes. Complexity is `low`: each cut is local prose with a clear rule and no state. Risk is `low`: two docs, a config
line, and comments; no check catches a link into a removed anchor from another file, so the design greps for them, and
the word and line targets are counts a reviewer can check. No check judges whether a shortened definition lost a fact a
reader needed, so review carries that.
