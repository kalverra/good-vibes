---
slug: count-final-gate-spend
status: implementing
created: "2026-12-05"
summary: Keep the final gate's spend in the saved gate state and price cache writes by their real lifetime, so a run's reported cost matches what its harnesses billed.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T18:36:33Z"
area: runs
complexity: low
risk: low
---

# Count every final-gate round in a run's cost

## Context

The `hold-blocked-turns` run (2026-12-05) reported $3.49 of Opus spend. Its Claude transcripts add up to about $13.40.
The 9 final-gate rounds ran across three orchestrator processes, because the run stopped twice on its round budget and
was resumed. The final gate keeps its running total in memory, so each restart begins at zero. The `final` checkpoint
counted only rounds 7 to 9: 3.02M of 9.32M reviewer cache-read tokens and 1.36M of 3.47M docs-pass tokens. The final
worker's spend is undercounted the same way.

The price was also wrong. Claude Code wrote every cache entry with the 1-hour lifetime, which costs twice the input
price. The catalog prices every cache write at the 5-minute rate. In this run, cache writes were 1.14M tokens, $9.14 of
the real total.

A cost report that is a quarter of the real bill hides the problems it exists to show.

## Goals and non-goals

Goals:

- A run's checkpoints, summary, and status report the same spend as its harness transcripts, across any number of
  restarts.
- A cache write is priced by its lifetime when the harness reports it.

Non-goals:

- Reducing the spend. `converge-review-loop` does that.
- Changing how task and phase checkpoints count usage. They already save it per checkpoint.

## Decision

Save the final gate's running spend in the gate's saved state, the way its round and verdicts are saved, and add each
round to it. Split cache-write tokens by lifetime when a harness reports the split, and price each part at its own rate,
falling back to today's single rate.

```mermaid
flowchart LR
  subgraph Before
    B1[gate total in memory] -->|restart| B2[total starts at zero]
    B3[cache writes] --> B4[one write price]
  end
  subgraph After
    A1[gate total in saved gate state]:::new -->|restart| A2[total carries on]
    A3[cache writes split by lifetime]:::new --> A4[5-minute and 1-hour prices]:::new
  end
  classDef new stroke-width:3px
```

Recomputing spend at the end from every transcript would also work. But it would duplicate the ledger reading each turn
already does, and it would fail for a harness whose session files are gone.

**Why `low` complexity.** It adds one saved field beside the gate's existing round state and one split in the usage
parse. Both follow patterns already in the code.

**Why `low` risk.** A mistake changes a reported number, never a run's result, and transcript fixtures with known totals
test both parts.
