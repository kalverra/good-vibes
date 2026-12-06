---
id: adr-count-final-gate-spend
title: Count every final-gate round in a run's cost
type: decision
summary: Keep the final gate's spend in the saved gate state and price cache writes by their real lifetime, so a run's reported cost matches what its harnesses billed.
area: runs
touched:
    - internal/harness
    - internal/orchestrate
    - internal/pricing
    - internal/runner
related:
    - herdr
    - implement-sessions
    - run-state
closed: "2026-12-05"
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

## Overview

A run's reported spend now matches its harness transcripts across restarts, and a Claude cache write is priced by its
lifetime instead of at a single rate.

```mermaid
flowchart LR
  subgraph Before
    B1[gate totals in memory] -->|resume| B2[resets to zero]
    B1 -->|first-review approval| B3[dropped: summary keeps no usage]
    B4[cache_creation_input_tokens] --> B5[one cache-write rate]
  end
  subgraph After
    A1[GateState.Spent saved with the run]:::new -->|resume| A2[keeps adding]
    A2 -->|fix round| A3[final checkpoint]:::new
    A2 -->|first-review approval| A4[fold into last checkpoint]:::new
    A3 --> A5[Spent cleared in the approval save]:::new
    A4 --> A5
    A6[ephemeral_1h_input_tokens]:::new --> A7[Usage.CacheWrite1hTokens]:::new
    A7 --> A8[runner turn delta]:::new
    A8 --> A9[Price.Estimate Tokens]:::new
    A10[anthropic: 2x input]:::new --> A9
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** A run that stops on the gate's round budget and resumes reports the same total as a single process.
- **Easier:** A gate that approves on its first review now counts its reviewer and worker spend instead of dropping it.
- **Easier:** A cost report is a trustworthy signal again: 1-hour Claude cache writes, the bulk of the real bill, price
  at 2× input rather than the 5-minute rate.
- **Easier:** The gate's spend has one owner (`GateState.Spent`) and one move into a checkpoint, so the run rollup and
  the phase rollup can no longer disagree about it.
- **Harder:** Callers of `pricing.Price.Estimate` pass a `Tokens` struct instead of five positional ints.
- **Harder:** The 1-hour rate is a provider-scoped derivation (a constant) rather than data, so a change to Anthropic's
  pricing rule needs a code change.
- **Revisit:** Whether to persist the 1-hour split in `orchestrate.Usage`, not just in the computed cost, if anything
  later needs to re-price an already-saved run.

## Alternatives considered

- **Rebuild the gate's spend at approval by re-reading every reviewer transcript.** Rejected: each turn already reads
  its ledger delta, so a second read would duplicate that logic, and it would silently miss spend whose session file is
  gone.
- **Keep the gate total in a local variable and pass it to `approveFinalGate`.** Rejected: that is the bug. The variable
  dies with the process, and the first-review path already dropped it.
- **Add a `cache_write_1h` field to the catalog parse.** Rejected: models.dev publishes no such field, so it would
  always be empty. A 2× derivation scoped to `anthropic` is correct for every current model, and an explicit catalog
  rate still wins if one appears.
- **Price all cache writes at the catalog rate.** Rejected: it was the second leak. Claude Code writes 1-hour entries at
  2× input while the catalog carries the 5-minute rate, undercharging every such write.

## Implementation notes

- The plan said `GateState.Spent` would use `json:"spent,omitempty"`. `omitempty` never omits a zero `Usage` struct and
  the modernize linter flags it, so the tag is `json:"spent,omitzero"`. Saved shape and behavior are otherwise
  unchanged.
- On a first-review approval the gate's spend folds into the last checkpoint, which the summary re-snapshot keeps. A run
  with no checkpoints would have nowhere to put it (`foldFinalUsage` returns early), though a final gate normally runs
  after at least one checkpoint.
- `orchestrate.Usage` still stores only `cache_write_tokens`, not the 1-hour split. Cost is computed in the runner, so
  views see the same token totals; only a consumer that wants to re-price a saved run would miss the split.
- The 1-hour rate is derived in one place (`withCacheWrite1h`) behind the existing lookup, including the unique-model
  path. An explicit `pricing.New` rate wins, other providers keep the `CacheWrite` fallback, and their cost does not
  change.
- The restart test runs two real runners over one project and asserts exact totals: the `final` checkpoint's usage, an
  empty `Spent` after approval, and a run rollup that counts nothing twice. A separate test covers the first-review
  fold.
- The in-flight window loss on a crash (an earlier `BeginWindow` replaces a saved window) is unchanged and remains
  outside this change.

## Follow-ups

- Store `CacheWrite1hTokens` in `orchestrate.Usage` if re-pricing a saved run from its tokens becomes a requirement.
- Replace the `anthropic` 2× constant with a published models.dev field when one appears, behind the same lookup, so
  `Estimate` stays unchanged.
- Close the in-flight crash leak: a turn that crashes mid-window still loses its spend and shows up as a gap between
  transcript totals and the run summary.
- Decide whether a first-review approval on a checkpoint-less run should land its spend on the summary checkpoint, or
  whether that state is unreachable enough to leave alone.

## Docs checked

- docs/concepts/implement-sessions.md — still true: it covers harness adapters and the picker's models.dev prices
  (input/output per million, cache and tier detail). The diff adds `Usage.CacheWrite1hTokens`, `Price.CacheWrite1h`, and
  a `Tokens` argument to `Estimate`, all of which feed run costing only. The picker's `Compact` and `Detail` output is
  unchanged, and the doc never describes cache-write pricing or the Claude ledger fields.
  (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: it says a harness with tokens but no cost, such as Claude Code, is priced from the
  models.dev catalog from each turn's delta. The runner still does that; it now also subtracts the 1-hour cache-write
  count and prices it at its own rate, which refines the number without changing the described flow. The telemetry
  paragraph lists the rollup sources as checkpointed work, unlanded lanes, and any open in-flight turn. It is not
  exhaustive (it already leaves out the close-out turn), and `docs/reference/run-state.md` owns the full list and was
  updated in this change. (docs:claude@claude-sonnet-5-5)
