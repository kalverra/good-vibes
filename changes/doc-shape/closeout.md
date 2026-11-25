# Close-out

## Overview

The change adds `internal/docshape`, a standard-library-only leaf that owns the flow's document shape. Every package
that writes or reads a flow file now takes its headings from that leaf, and one function strips hint comments
everywhere, including ADR assembly.

```mermaid
flowchart LR
  subgraph Before
    B1[config: 15 copied names<br/>drift test imports change + check]
    B2[change: headings, Goals alias x2,<br/>closed-comment-only strip]
    B3[check: design sections, Goals alias]
    B4[docs lint: Goals alias]
    B5[orchestrate: summary and handoff literals]
    B6[lens: own strip rule and --> check]
    B7[ADR assembly: copies hints raw]
  end
  subgraph After
    S[docshape<br/>headings, section lists, Headings,<br/>IsLensReserved, StripHints, FitsInHint]:::new
    S --> A1[config: lens title check]
    S --> A2[docs lint]
    S --> A3[change: record, close-out, PR body,<br/>handoff, ADR strips hints]
    S --> A4[check]
    S --> A5[lens]
    S --> A6[orchestrate: summary writer and lane]
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** adding or renaming a flow heading now means editing one leaf instead of chasing spellings across config,
  docs, change, check, lens, and orchestrate.
- **Easier:** the summary writer, the handoff writer, and every reader share constants, so a renamed heading breaks at
  compile time instead of silently failing to parse.
- **Easier:** hints are stripped by one rule, so guidance cannot reach an ADR, a PR body, or a close-out body through a
  caller that forgot to strip.
- **Harder:** `docshape` is imported by six packages, so a change to a name or the hint rule touches every reader at
  once; the full-text goldens and summary tests are the safety net.
- **Harder:** `IsLensReserved` is built from named lists rather than all constants, so adding a flow heading requires a
  separate judgment about whether a lens may use that title.
- **Revisit:** design-stage lens sections are still not carried into the ADR; that remains a repo-lenses policy
  question.

## Alternatives considered

- **Leave the names in `change` and let config learn them through a callback.** Rejected: config validates lenses while
  loading, before any caller could register names, so the validation would have nothing to check against.
- **Put the names in `markdown`.** Rejected: `markdown` is a generic parser, and flow section names are policy, not
  parsing.
- **Keep two strip rules, `StripClosed` and `StripHints`.** Rejected: it preserves the split this change exists to
  remove, and the only difference is a malformed unclosed comment.
- **Spare `good-vibes:` markers from `StripHints`.** Rejected: it would change the lens filled check for a section that
  holds only a marker, and proposals do not use generated regions.

## Implementation notes

- The design counted four `Done` sites in `change/handoff.go`; there were five, including the `AssembleHandoff` writer.
  All five now use `docshape.HandoffDone`, so the writer and its readers cannot drift.
- Phase 1 had to repoint `orchestrate/summary.go`'s two constants and adjust the drift test early, because the heading
  constants left `change` before Phase 2's hint work started.
- The final fix caught a placeholder writer and two summary fallback messages that still spelled `## Done`; both now use
  the constant, so a future rename cannot quietly stop a placeholder note from parsing as a placeholder.
- `StripHints` cuts at the first unclosed `<!--` and does not trim. A copied proposal section whose hints are stripped
  to nothing keeps its heading, matching the existing empty-section behavior.

## Follow-ups

- Propose a repo-lenses policy for carrying design-stage lens sections into the ADR, so a maintainer knows whether design
  guidance belongs in the permanent record.
