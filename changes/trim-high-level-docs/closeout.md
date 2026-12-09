# Close-out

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
