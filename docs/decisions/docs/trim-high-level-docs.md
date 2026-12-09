---
id: adr-trim-high-level-docs
title: Trim the glossary and architecture to what planners need
type: decision
summary: Cut the glossary to words a reader meets outside the code and shrink the architecture prose to what its diagrams cannot say.
area: docs
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - good-vibes.toml
    - internal/fsx
    - internal/gate
    - internal/orchestrate
    - internal/runview
related:
    - architecture
    - glossary
    - herdr
    - orchestrated-runs
closed: "2026-12-09"
builds_on:
    - adr-architecture-prose-budget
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

## Overview

The glossary now names only words a planner meets outside the code, and the architecture states only what its diagrams
cannot say. Each cut term's fact moved to a comment beside the code it describes, and the dropped architecture prose
links to the concept or guide that owns it.

```mermaid
flowchart LR
  subgraph Before
    G1["glossary: 99 terms, 4,786 words<br/>definitions retell code"]
    A1["architecture: 907 prose words<br/>25-line cap, raised to fit"]
  end
  subgraph After
    G2["glossary: 87 terms, 2,940 words<br/>at most 3 sentences each"]
    C2["facts beside their code<br/>turnGuard, checkpointKind, Run.Usage,<br/>ReviewPlan, PhaseState,<br/>Result.Fingerprint"]
    A2["architecture: 514 prose words<br/>10-line cap in good-vibes.toml"]
    L2["links for what moved out<br/>orchestrated runs, change lifecycle, Herdr"]
  end
  G1 -->|cut 12 code-only terms| G2
  G1 -.->|fact moves to a code comment| C2
  A1 -->|trim restated prose| A2
  A1 -.->|link the owning concept or guide| L2
  PLANNER[planner reads both first] --> G2
  PLANNER --> A2
```

## Consequences

- **Easier:** A planner reads about 1,800 fewer glossary words and 390 fewer architecture words before every proposal
  and design, without losing a rule from the architecture's Invariants section.
- **Easier:** Every surviving definition says what the thing is in at most three sentences, so a lookup ends at the term
  instead of a manual.
- **Easier:** A word that only the code uses now has its definition where a reader meets it, in the comment beside the
  type or function.
- **Easier:** The 10-line cap holds the map shape. A section that grows past it fails `docs lint`, so the doc cannot
  drift back the way the 25-line cap let it.
- **Easier:** No heading or `_Avoid:_` line moved, so every cross-file link into the glossary still resolves and no ADR
  needed a link fix.
- **Harder:** Cutting a glossary term now means first finding the code comment that will carry its fact, so the glossary
  can no longer hold a long definition just because it is handy.
- **Harder:** The tightest architecture section, Invariants, sits at 9 of its 10 prose lines. A new invariant needs a
  cut elsewhere, or a cap raise in the same change that says why.
- **Harder:** The glossary is a planner vocabulary, not a run-internals reference. A word the code prints but no doc
  names has no entry, and the comment beside the type is the only definition.
- **Revisit:** Whether 10 lines still fits once a new invariant, adapter, or storage row lands, and whether the next
  change raises the cap instead of splitting a section.
- **Revisit:** Whether `Follow-up` losing "not a blocking finding" and `ADR` losing its area folder cost a planner
  anything. `Blocker`, `Area`, and the concepts still state both.

## Alternatives considered

- **A lint rule that caps glossary size or flags code names.** It cannot tell a domain word from a struct name: `Run`
  and `Phase` are both. Any threshold would cut a word a planner uses or keep one they never see.
- **A separate reference glossary for run-internals terms.** It keeps every word the docs use, but most of the savings
  came from shorter definitions, not fewer terms. A second glossary adds a file to keep in sync and a place for long,
  code-retelling definitions to grow back.
- **Keeping the 25-line cap and trusting review to hold the prose down.** That is the arrangement that produced 907
  words: the cap was raised to fit the doc instead of the doc cut to fit the cap, and the doc already filled it. A cap
  the doc already meets can only be raised.
- **Keeping all 99 terms and only shortening them.** It would have passed the word target, but it leaves twelve entries
  that only name a Go type, which is the cost the keep test exists to remove.

## Implementation notes

- The design's baseline was stale. It assumed the embedded architecture cap was still 25 lines; the dependency change
  had already lowered the embedded defaults to 12 lines and 700 words, while this repo's override stayed at 25. Setting
  10 makes this repo stricter than the default, which is the intent: the override now earns its place instead of
  repeating a default.
- The plan expected to "mostly check" existing comments; six of the twelve needed an edit. Five were caught in the
  glossary phase. The final gate caught the sixth: `Result.Fingerprint` said "fresh durations" but not the
  `ok <pkg> 0.3s` timing lines or `(cached)` markers it strips.
- `internal/fsx/fsx.go` gained three `//nolint:gosec` directives. The gate's newer `golangci-lint` flags the package's
  deliberate 0644 file and 0755 directory modes. Comment-only, but the design did not list a lint suppression, so
  whether the intent belongs in the code or in the lint config is still open.
- The cross-file-anchors ADR lost its link into this change folder, since `rumdl` fails on it and `done` deletes the
  target. The rewrap is harmless history, but that ADR's own follow-ups still name
  `changes/trim-high-level-docs/design.md` and ask to settle the 907-word budget. Both go stale when this folder goes.
- Two small departures from the design's keep column: Entry and flow keeps one clause on `tui` rendering the landing
  screen, because `cli` holding no landing state only means something against it; and the Lenses link points at
  `change-lifecycle.md#lenses`, the section that owns the fact.
- The `good-vibes` binary on `PATH` is older than the per-heading prose count. It reports "Code map has 14 prose lines"
  and "Cross-cutting concerns has 16" against the new cap. The worktree build (`go run ./cmd/good-vibes docs lint`)
  passes with only the two pre-existing warnings, so a stale install is the first thing to check before trusting a lint
  error on this doc.

## Follow-ups

- **Rewrite the cross-file-anchors ADR's two stale follow-ups.** One points at `changes/trim-high-level-docs/design.md`,
  which `done` deletes; the other asks to bring `ARCHITECTURE.md` under the 700-word cap, which this change did. Strike
  both or record the outcome beside them: a closed follow-up is the only part of that ADR a reader still acts on.
- **Flag links from an ADR into a `changes/` folder.** That ADR was written while this change was active and linked its
  proposal, which rots on close. A lint rule or review note for `docs/decisions/` links under `changes/` would catch the
  next one before it lands.
- **Decide where the `internal/fsx` file-mode exemption lives.** Keep the three `//nolint:gosec` directives with their
  intent comments, or move the exclusion into the lint config so the next reader of that config sees it.
- **Fix the `build-version` ADR summary.** `docs/decisions/release/build-version.md` has a 38-character summary, under
  lint's 40-character floor. Write it as a full sentence so `docs lint` stops warning.
- **Split the `orchestration` ADR area.** It holds 27 live ADRs against a 25 cap. Moving one coherent group, such as the
  gate or review ADRs, into a new declared area clears the warning and keeps the area index readable.

## Docs checked

- docs/concepts/orchestrated-runs.md — still true: the fix only extends the `Result.Fingerprint` doc comment in `internal/gate/gate.go` to name the dropped durations, `ok <pkg> 0.3s` timing lines, and `(cached)` markers. No behavior changed. The concept still says a run stops on three identical verify failures, and it does not describe how the fingerprint is normalized. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: the only change under its `internal/runview` coverage is a comment on `PhaseState` that names its three values (done, active, queued). No behavior changed. The guide's panel, banner, **Open**, **Resume**, and dashboard text still matches the code, and it still owns the banner detail that ARCHITECTURE.md now drops and links to. (docs:claude@claude-sonnet-5-5)
