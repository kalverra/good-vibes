---
id: adr-keep-review-rounds
title: Keep every review round's verdict
type: decision
summary: Every final and handoff review round keeps its own verdict file, so analysis sees the findings that forced a fix round, not only the approval that ended it.
area: review
touched:
    - internal/analyze
    - internal/orchestrate
    - internal/orchestrate/testdata/round_trace
    - internal/runview
related:
    - analyze-reviews
    - herdr
    - orchestrated-runs
    - run-state
closed: "2026-12-04"
---

# Keep every review round's verdict

## Context

A final review that asks for changes starts a fix round, and the next round reviews again. Both rounds write the same
verdict file, and the run deletes it before each round. Only the last verdict survives, and the last verdict is almost
always an approval. Handoff reviews work the same way. Task and phase reviews already put the round in the file name, so
they keep every round.

The loss is large. In the last 34 runs, 29 needed a second final round, so round one asked for changes in 85% of them.
On disk, though, 83 of 84 final verdicts read `approve`. `good-vibes analyze` reads those files and reports 51 findings
in 7 of 87 runs. The round-one findings survive only by accident, inside the final worker's log: about 170 of them
across 52 runs. Most are code findings, and 45 of those runs had at least one.

So the history we use to tune reviews shows the wrong picture. It looks like reviews approve everything and comment
mostly on docs. In fact they reject most changes on round one, mostly for code. The change `docs-for-their-readers`
needs the round-one record to show whether doc findings fall.

```mermaid
flowchart LR
  R1[final round 1: changes] -->|writes| F[final-review verdict]
  F -->|deleted before round 2| X[lost]
  R2[final round 2: approve] -->|writes| F
  F --> AN[analyze, status views]
  R1 -.->|only copy| LOG[final worker log]
```

## Goals and non-goals

**Why now:** two planned changes, this repo's review tuning and `docs-for-their-readers`, judge their success by review
findings. Without the round-one record, analysis cannot show whether either one worked.

**Success looks like:**

- Every final and handoff review round leaves its own verdict file in the run folder, and so does each doc re-ask.
- `analyze` reads every round. Its counts, clusters, and `repeated_next_round` cover final and handoff reviews the way
  they already cover task reviews.
- Status views, the watch frame, and the dashboard still show the newest verdict, as they do today.
- The run-state reference names the round in every verdict file, and the analysis guide explains how rounds count.

**Non-goals:**

- Backfilling old runs from worker logs. Old runs stay partial, and the analysis guide says so.
- Changing what reviewers write, or how a verdict gates a round.
- Telling a later-round reviewer what it said earlier. A reviewer that resumes its session already holds it.

## Decision

Put the round in every verdict file name, the way task and phase reviews already do. Readers that want the newest
verdict pick the highest round. `analyze` reads them all.

```mermaid
flowchart LR
  subgraph Before
    B1[final round 1] --> BF[one verdict per reviewer]
    B2[final round 2] -->|replaces| BF
    BF --> BA[analyze sees round 2 only]
  end
  subgraph After
    A1[final round 1] --> AF1[round 1 verdict]:::new
    A2[final round 2] --> AF2[round 2 verdict]:::new
    AF1 --> AA[analyze sees every round]
    AF2 --> AA
    AF2 -->|newest| AV[status views]
  end
  classDef new stroke-width:3px
```

**Why this way.** It reuses the naming that task reviews already use, so readers handle one grammar instead of a special
case for the final gate. Two alternatives fall short:

- **Copying the old file aside before round two** keeps the data, but every reader still needs a second rule.
- **Parsing round-one findings out of the worker log** depends on a terminal scrape that is cut off at about 500 lines.

**Why `low` complexity.** It follows an existing naming pattern in two writers and three readers. It adds no new state
and no new cross-package contract.

**Why `low` risk.** Run-folder files are local runtime state. A naming mistake shows up at once in the analyze, status,
and run-view tests that already parse these files. Old runs keep their old names, so readers accept both.

## Overview

Every final review round now writes its own artifacts under a run-wide round number, `final_reviews`. `analyze` reads
all of them; `runview` still shows the newest.

```mermaid
flowchart LR
  subgraph Before
    B1[final round 1: changes] --> BV["final-review-1.md"]
    B2[final round 2: approve] -->|overwrites| BV
    BV --> BA[analyze sees round 2 only]
  end
  subgraph After
    C["run record: final_reviews = k"] --> A1["round 1 verdict, docs, logs, packet<br/>final-review-r1-1.md, final-r1/"]
    C --> A2["round 2 verdict, docs, logs, packet<br/>final-review-r2-1.md, final-r2/"]
    A1 --> AN[analyze counts every round<br/>and repeated_next_round]
    A2 --> AN
    A2 -->|newest| AV[runview, status, watch]
  end
```

## Consequences

- **Easier:** `analyze` sees the findings that forced a fix round, not just the approval that ended it. Final-scope
  findings now feed clusters, counts, and `repeated_next_round`.
- **Easier:** a run folder tells the whole story of its final gate. Each round keeps its verdict, doc re-ask, logs,
  prompt, and diff packet, so a later round cannot erase the evidence for why it exists.
- **Easier:** status readers need no special rule for the final gate. They pick the newest verdict by mtime, with a
  parsed-round tie-break, the same way they handle task and phase reviews.
- **Harder:** readers must accept two name forms for final verdicts. New files carry `r<k>`; legacy
  `final-review-<n>.md` files parse at round 0 and stay out of repeat counts.
- **Harder:** each extra round leaves one more verdict and one more reviewer log in the run folder, a few KB each.
- **Revisit:** whether pre-change runs should be backfilled from worker logs, and whether handoff reviews would need
  round names if they ever gain a round loop.

## Alternatives considered

- **Copy the old verdict aside before round two.** It keeps the data, but every reader needs a second rule to find the
  copy, and the folder no longer matches the task-review naming grammar. Rejected in favor of one round-in-the-name
  scheme.
- **Parse round-one findings out of the final worker log.** The findings are there today, but reading them depends on a
  terminal scrape that truncates at about 500 lines. Rejected as the source of record.
- **Scan the run folder for the highest `k`.** No state needed, but a turn that crashed before archiving would reuse a
  number, and two readers would each derive the same fact. Rejected for a saved counter.
- **Keep the counter on `GateState`.** A resume resets its round and a resync replaces the whole struct, so the counter
  would restart and overwrite packets. Rejected for a field on the run record.
- **Rename handoff verdicts too.** Handoffs run once per phase, outside any round loop, so a rename would touch three
  readers for no recovered data. Rejected; their names and readers stay as they were.

## Implementation notes

- The proposal said the change added no new state, but the gate's `Round` proved unusable: a resume resets it and a
  resync replaces it. The counter landed on the run record and is saved before each review round. A crash between that
  save and the turn can skip a round number, but it cannot reuse one.
- The proposal treated handoff reviews like the final gate. They do not have rounds; they run once per phase. Only the
  final gate's artifacts changed.
- Legacy runs remain readable without a migration. Their old verdict loads as round 0, `runview` still returns it, and
  their earlier rounds cannot be reconstructed from the run folder.
- Doc re-ask files sit outside the repeat count because the analyze pattern requires a whole-review name; the `-docs.md`
  suffix does not match.

## Follow-ups

- Decide whether to recover round-one final findings for pre-change runs from their final worker logs, or declare those
  runs permanently partial. The proposal measured about 170 findings across 52 runs.
- Use the new round record to compare doc findings before and after `docs-for-their-readers` lands, which is the
  question that motivated this change.
- Clear the pre-existing `summary-short` docs lint warning in `docs/decisions/release/build-version.md`.
- Add a `runview` case for a legacy verdict and a new verdict with the same mtime, so the fallback path is pinned.

## Docs checked

- docs/guides/herdr.md — still true: it names agents (`<slug>-final-reviewer`) and says a review pill opens the newest
  final verdict. Both hold, because `runview` still picks the newest verdict and the agent names did not change. It
  names no final verdict file. (claude@claude-sonnet-5-5)
