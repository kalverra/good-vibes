---
slug: keep-review-rounds
status: implementing
created: "2026-12-04"
summary: Every final and handoff review round keeps its own verdict file, so analysis sees the findings that forced a fix round, not only the approval that ended it.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-04T17:24:08Z"
area: review
complexity: low
risk: low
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
