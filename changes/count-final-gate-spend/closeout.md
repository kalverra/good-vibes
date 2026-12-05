# Close-out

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
- **Easier:** A cost report is a trustworthy signal again: 1-hour Claude cache writes, the bulk of the real bill, price at
  2× input rather than the 5-minute rate.
- **Easier:** The gate's spend has one owner (`GateState.Spent`) and one move into a checkpoint, so the run rollup and the
  phase rollup can no longer disagree about it.
- **Harder:** Callers of `pricing.Price.Estimate` pass a `Tokens` struct instead of five positional ints.
- **Harder:** The 1-hour rate is a provider-scoped derivation (a constant) rather than data, so a change to Anthropic's
  pricing rule needs a code change.
- **Revisit:** Whether to persist the 1-hour split in `orchestrate.Usage`, not just in the computed cost, if anything
  later needs to re-price an already-saved run.

## Alternatives considered

- **Rebuild the gate's spend at approval by re-reading every reviewer transcript.** Rejected: each turn already reads its
  ledger delta, so a second read would duplicate that logic, and it would silently miss spend whose session file is gone.
- **Keep the gate total in a local variable and pass it to `approveFinalGate`.** Rejected: that is the bug. The variable
  dies with the process, and the first-review path already dropped it.
- **Add a `cache_write_1h` field to the catalog parse.** Rejected: models.dev publishes no such field, so it would always
  be empty. A 2× derivation scoped to `anthropic` is correct for every current model, and an explicit catalog rate still
  wins if one appears.
- **Price all cache writes at the catalog rate.** Rejected: it was the second leak. Claude Code writes 1-hour entries at 2×
  input while the catalog carries the 5-minute rate, undercharging every such write.

## Implementation notes

- The plan said `GateState.Spent` would use `json:"spent,omitempty"`. `omitempty` never omits a zero `Usage` struct and the
  modernize linter flags it, so the tag is `json:"spent,omitzero"`. Saved shape and behavior are otherwise unchanged.
- On a first-review approval the gate's spend folds into the last checkpoint, which the summary re-snapshot keeps. A run
  with no checkpoints would have nowhere to put it (`foldFinalUsage` returns early), though a final gate normally runs
  after at least one checkpoint.
- `orchestrate.Usage` still stores only `cache_write_tokens`, not the 1-hour split. Cost is computed in the runner, so
  views see the same token totals; only a consumer that wants to re-price a saved run would miss the split.
- The 1-hour rate is derived in one place (`withCacheWrite1h`) behind the existing lookup, including the unique-model path.
  An explicit `pricing.New` rate wins, other providers keep the `CacheWrite` fallback, and their cost does not change.
- The restart test runs two real runners over one project and asserts exact totals: the `final` checkpoint's usage, an
  empty `Spent` after approval, and a run rollup that counts nothing twice. A separate test covers the first-review fold.
- The in-flight window loss on a crash (an earlier `BeginWindow` replaces a saved window) is unchanged and remains outside
  this change.

## Follow-ups

- Store `CacheWrite1hTokens` in `orchestrate.Usage` if re-pricing a saved run from its tokens becomes a requirement.
- Replace the `anthropic` 2× constant with a published models.dev field when one appears, behind the same lookup, so
  `Estimate` stays unchanged.
- Close the in-flight crash leak: a turn that crashes mid-window still loses its spend and shows up as a gap between
  transcript totals and the run summary.
- Decide whether a first-review approval on a checkpoint-less run should land its spend on the summary checkpoint, or
  whether that state is unreachable enough to leave alone.
