---
id: adr-doc-shape
title: Give the flow's document shape one leaf module
type: decision
summary: Add a small leaf module for the flow's document shape.
touched:
    - ARCHITECTURE.md
    - internal/change
    - internal/check
    - internal/config
    - internal/docs
    - internal/docshape
    - internal/lens
    - internal/orchestrate
    - internal/templates
related:
    - architecture
    - change-lifecycle
    - config
    - doc-front-matter
    - git-hooks
    - living-docs
    - orchestrated-runs
area: docs
closed: "2026-11-24"
---

# Give the flow's document shape one leaf module

## Context

The flow writes and reads a fixed set of Markdown shapes: the proposal, design, close-out, handoff, and run summary
sections, the "Goals" alias for "Goals and non-goals", and hint comments that templates put in each section. After
`change-record` and `deep-lens` land, most of this has an owner. Three gaps remain.

**Config keeps a copy of every section name.** Config rejects a lens whose title collides with a flow section. It cannot
import `change` or `check`, so it keeps its own list of fifteen names. A config test imports `change` and `check` to
catch drift. The "Goals" alias is also spelled in `check`, in `change` (twice), and in the docs linter, which needs it
for the decision doc type and sits below `change`.

**The run summary contract is split.** `orchestrate` writes `## Phases`, `#### Done`, and `## Docs checked` as string
literals. `change` reads the same headings back for the PR body and the ADR. Nothing ties the writer to the readers, and
the handoff's `## Done` is spelled again in `change` and in the run lane.

**"Body with hints stripped" has three rules.** Templates write guidance as `<!-- -->` comments, and the lens loader
rejects guidance that contains `-->`. After `deep-lens`, the lens filled check drops closed comments and treats an
unclosed one as running to the end. The close-out reader and the PR body drop only closed comments. ADR assembly drops
none. It copies proposal sections raw, so a lens guidance comment left above the prose lands in the lasting ADR. Check
only asks for prose outside the comment, not for the comment to go, so nothing stops this. No ADR in this repo shows it
yet, because this repo has no lenses.

```mermaid
flowchart LR
  CFG[config: own copy of names] -.->|drift test imports| CH[change]
  CFG -.-> CK[check: design names, Goals alias]
  DL[docs lint: Goals alias]
  OR[orchestrate summary: writes literals] -.->|same headings, by hand| CH
  LN[lens: strip rule A] --- CHC[change close-out, PR body: strip rule B]
  ADR[change ADR assembly: no strip]
```

## Goals and non-goals

**Why now:** `change-record` adds heading constants inside `change`, and `deep-lens` moves one strip rule into `lens`.
Each is the right local step, but config, docs, and orchestrate still cannot share them. Doing this right after both
finishes the job while the code is fresh.

**Success looks like:**

- One leaf module, with no internal imports, holds the flow's section names, the "Goals" alias, the summary and handoff
  headings, and the hint-comment rule. Config, docs, change, check, lens, and orchestrate read from it.
- Config validates lens titles against that module. Its copy of the names and the cross-package drift test are gone.
- The summary writer and its readers name each heading through the same constant.
- One function answers "this body with hints stripped", and one answers "can this text sit inside a hint". Lens, check,
  close-out, PR body, and ADR assembly all use them.
- ADR assembly strips hint comments from the sections it copies, so guidance never reaches an ADR. A test proves a lens
  section's guidance comment does not leak.
- Scaffolds, check messages, PR bodies, and summaries stay byte-identical. The one output change is ADRs losing hint
  comments.

**Non-goals:**

- What a change's record holds and where its files live. `change-record` owns that; this change only moves its heading
  constants into the leaf.
- Which lens sections exist, the filled check, and the reviewer block. `deep-lens` owns them; this change only swaps the
  strip function lens calls.
- Carrying design-stage lens sections into the ADR. That is a repo-lenses policy question for its own proposal.
- Close order, force, and provenance in `done`. `close-step` owns those.
- Generated-region and `good-vibes:unchecked` markers. They are machine markers with their own parser, not hints.
- Section parsing itself. `markdown` stays the generic reader; the leaf only names what the flow looks for.

## Decision

Add a small leaf module for the flow's document shape. It names the sections each flow file has, the aliases, and the
summary and handoff headings, and it owns the hint-comment rule. Every package that writes or reads those shapes imports
it instead of spelling them.

```mermaid
flowchart LR
  subgraph Before
    B1[config: copied names + drift test]
    B2[change: names, Goals alias x2, strip rule B]
    B3[check: design names, Goals alias]
    B4[docs lint: Goals alias]
    B5[orchestrate: summary heading literals]
    B6[lens: strip rule A, rejects -->]
    B7[ADR assembly: copies hints]
  end
  subgraph After
    S[NEW doc shape: names, aliases, headings, hint rule]:::new
    S --> A1[config: built-in title check]
    S --> A2[docs lint]
    S --> A3[change: record, close-out, ADR strips hints]
    S --> A4[check]
    S --> A5[lens]
    S --> A6[orchestrate: summary writer]
  end
  classDef new stroke-width:3px
```

**Why this way.** Leaving the names in `change` keeps config's copy, because config sits below `change`. Moving them
into `markdown` would mix flow policy into a generic parser. A leaf with no internal imports is the only home every
layer can reach, and it stays small: names and one text rule.

**Why `low` complexity.** It moves constants and one regex into a new package and repoints callers. The only judgment is
picking one strip rule (closed comments, unclosed runs to the end) and checking each caller still gets today's output.

**Why `low` risk.** Scaffold goldens, check messages, PR body and summary tests pin today's output, so a slip fails a
unit test. The ADR change only removes comments, and a new test pins it.

**Why amend `architecture`.** The storage diagram gains the leaf module and its edges to the packages that read it.

**Honest size.** After `change-record` and `deep-lens`, this change is mostly deletion: one config copy, one drift test,
five alias spellings, two strip regexes. The ADR hint leak is the only behavior fix.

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

- Propose a repo-lenses policy for carrying design-stage lens sections into the ADR, so a maintainer knows whether
  design guidance belongs in the permanent record.

## Docs checked

- docs/concepts/living-docs.md — still true: `lintSections` behavior is unchanged. The Goals alias now comes from
  `docshape.Headings`, and the doc does not describe the alias spelling. (claude@claude-sonnet-5-5)
- docs/concepts/orchestrated-runs.md — still true: summary headings and bytes are unchanged (golden files untouched),
  and the placeholder note and `## Docs checked` description still match what the writers and `done` use.
  (claude@claude-sonnet-5-5)
- docs/guides/git-hooks.md — still true: `check` findings and messages are byte-identical; only the source of the
  section lists moved. (claude@claude-sonnet-5-5)
- docs/reference/config.md — still true: a lens title must not reuse a built-in heading. The same 15 names are rejected,
  now through `docshape.IsLensReserved`. (claude@claude-sonnet-5-5)
- docs/reference/doc-front-matter.md — still true: the decision type's required sections (Context, Goals and non-goals,
  Decision) and the alias rule are unchanged. (claude@claude-sonnet-5-5)
