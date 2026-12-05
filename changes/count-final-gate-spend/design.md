# Design: Count every final-gate round in a run's cost

## Context

Two independent leaks make a run's reported cost lower than its bill.

**The final gate keeps its spend in a local variable.** `finalGate` in `internal/orchestrate/final.go` declares
`var totals Usage`. The `work` closure adds the final worker's closed window to it, and the `review` closure adds each
round's `spendWindow` result. `approveFinalGate` hands `totals` to the `final` checkpoint (`kindFinal`, `usageGiven`).
The variable lives only as long as one orchestrator process. A resume calls `finalGate` again with `totals` at zero, so
the `final` checkpoint counts only the rounds of the last process. In `hold-blocked-turns`, that was rounds 7 to 9 of 9.

There is a second path that loses all of it. When the gate approves with no fix round (`gate.Verify == ""` and
`gate.Attempt <= 1`), `approveFinalGate` calls `foldSummary`, a `kindSummary` checkpoint with `usageNone`, and drops
`totals`. A gate that approves on its first review records no reviewer spend at all.

`GateState` (`internal/orchestrate/state.go`) is saved with the run and survives restarts. A resume resets `Gate.Round`
and the verify-failure budget, but keeps the rest. The run rollup, `Run.Usage(scopeRun)` in
`internal/orchestrate/rollup.go`, sums checkpoints, unlanded lanes, the open `InFlight` window, and `Closeout.Usage`.
That last field is the precedent for spend that belongs to the run but not to a checkpoint.

```mermaid
flowchart LR
  W[final worker window] --> T["totals (local var)"]
  R[review spendWindow] --> T
  T -->|fix round ran| F[final checkpoint usage]
  T -->|no fix round| X[dropped: summary uses usageNone]
  RS[resume] -->|new process| T0[totals = 0]
```

**Cache writes have one price.** `harness.Usage` (`internal/harness/activity.go`) carries `CacheWriteTokens` as a part
of `InputTokens`. The Claude ledger (`internal/harness/claude_ledger.go`) reads each hosted session's JSONL and maps
`cache_creation_input_tokens` to `CacheWriteTokens`. The same usage object also carries
`cache_creation.ephemeral_5m_input_tokens` and `ephemeral_1h_input_tokens`, which the ledger ignores. The runner
(`roleAdapter.usage` in `internal/runner/runner.go`) prices a ledger total with no cost through
`pricing.Price.Estimate`. That function charges every cache write at `Price.CacheWrite`. models.dev publishes only
`cache_write`, which is Anthropic's 5-minute rate (1.25× input; Opus 5.5 is $4 input, $5 write). Claude Code writes
1-hour entries at 2× input.

Other paths need no change, but the new split must leave them as they are:

- Headless Claude reports `total_cost_usd` from Claude Code itself (`claude_activity.go`), so its cost is already right.
- OpenCode reports its own cost through its export.
- agy reports no cache writes.

All three leave the 1-hour count at zero.

`docs/reference/run-state.md` is generated from the comments in `internal/orchestrate/doc.go`. The usage paragraph there
says what run usage sums and which harnesses report cache writes.

## Approach

### Gate spend lives on the gate

Add `Spent Usage` (`json:"spent,omitzero"`) to `GateState`. It holds the gate's spend that no checkpoint holds yet. The
`work` and `review` closures add their window to `state.Spent` instead of the local `totals`, and the next save persists
it. A resume reads it back and keeps adding. The round and budget resets leave it alone, and so does the `GateState`
that `resync` creates only when none exists.

```mermaid
sequenceDiagram
  participant G as finalGate
  participant S as GateState.Spent
  participant C as checkpoints
  G->>S: worker window (each fix round)
  G->>S: review spendWindow (each review round)
  Note over G,S: saved with the run, so a restart keeps it
  alt fix round ran
    G->>C: final checkpoint with Usage = Spent
  else approved on first review
    G->>C: add Spent to last checkpoint, then summary
  end
  G->>S: clear Spent in the same save as approval
```

`approveFinalGate(todo)` takes no usage argument and reads `gate.Spent` instead. With a fix round, the `final`
checkpoint gets it as today. Without one, it adds `gate.Spent` to the last checkpoint's usage before `foldSummary`. This
is the same fold `foldPhaseUsage` does for phase review spend. The summary re-snapshot keeps the record's usage, so the
fold survives. Either way, `Spent` is cleared and `Stage` is set to approved in the one `r.save()` that ends the
function, so no saved state counts the spend twice.

`Run.Usage(scopeRun)` adds `run.Gate.Spent` beside `Closeout.Usage`. A run that stops mid-gate, or is still in the gate,
then reports what the gate has spent so far. Phase scope leaves it out until a checkpoint holds it, because the gate
belongs to no single phase until approval writes it to the last one.

Rejected: rebuilding the gate's spend at approval by re-reading every reviewer transcript. Each turn already reads its
ledger delta, so a second read would duplicate that logic. It would also miss spend whose session file is gone.

### Price cache writes by lifetime

```mermaid
flowchart LR
  L[Claude session JSONL] -->|cache_creation.ephemeral_1h_input_tokens| U[harness.Usage.CacheWrite1hTokens]:::new
  L -->|cache_creation_input_tokens| U2[harness.Usage.CacheWriteTokens]
  U --> D[runner delta]
  U2 --> D
  D --> E["Price.Estimate(Tokens)"]:::new
  C[catalog: cache_write = 5m rate] --> P[Price]
  A[provider anthropic, no 1h rate]:::new -->|derive 2x input| P
  P --> E
  classDef new stroke-width:3px
```

- `harness.Usage` gains `CacheWrite1hTokens`, a part of `CacheWriteTokens` the way `CacheWriteTokens` is a part of
  `InputTokens`. The Claude ledger reads `message.usage.cache_creation.ephemeral_1h_input_tokens` and sums it in
  `claudeTotals`. A transcript without the `cache_creation` object leaves it zero.

- The runner's delta subtracts the previous total's `CacheWrite1hTokens`, like the other token fields.

- `pricing.Price` gains `CacheWrite1h`. `Estimate` takes one `Tokens` struct, since five positional ints invite a
  swapped argument, and the runner is its only production caller:

  ```go
  type Tokens struct{ Input, CacheRead, CacheWrite, CacheWrite1h, Output int }
  // 5m part = CacheWrite - CacheWrite1h at CacheWrite (fallback Input);
  // 1h part at CacheWrite1h (fallback CacheWrite, then Input).
  ```

- The 1-hour rate is derived, not fetched. When a price is resolved for the `anthropic` provider and the catalog sets no
  1-hour rate, the lookup sets `CacheWrite1h = 2 × Input`, Anthropic's published rule (5-minute writes are 1.25×). This
  is the only provider whose harness reports the split. Every other price keeps `CacheWrite1h` at zero and falls back to
  `CacheWrite`, so its cost does not change.

Rejected: adding a `cache_write_1h` field to the catalog parse. models.dev publishes no such field today, so the field
would always be empty. A derivation scoped to one provider is right for every current Anthropic model, and a published
field could replace it later without changing `Estimate`.

`orchestrate.Usage` does not save the split. The cost carries it, and the existing `cache_write_tokens` total stays the
number views show.

## Verification

- **Restart mid-gate (the `hold-blocked-turns` undercount).** Use a fake final reviewer that spends a fixed usage per
  turn and returns `changes` for two rounds, then `approve`, with final `max_rounds = 1`. The fake final worker also
  spends a fixed usage. Run until the gate stops on its round budget, resume the run in a new `runner`, and approve.
  - The `final` checkpoint's usage equals every round's reviewer and worker spend, across both processes.
  - `Gate.Spent` is empty after approval, and `Run.Usage(scopeRun)` equals the sum of checkpoints and closeout. Nothing
    is counted twice.

- **Stopped mid-gate.** After the first process stops, the saved state carries `gate.spent`, and `Run.Usage(scopeRun)`
  includes it.

- **Approve on the first review.** With no verify failure and an approving first round, the last checkpoint's usage
  grows by the reviewer's spend. The summary checkpoint keeps it, and the run total includes it once.

- **Cache-write lifetimes.** A Claude JSONL fixture has three messages:
  - 1,000 tokens written at 1 hour (`ephemeral_1h_input_tokens: 1000`);
  - 1,000 tokens written at 5 minutes;
  - one legacy line with only `cache_creation_input_tokens`.

  `SessionUsage` returns `CacheWriteTokens = 3000` and `CacheWrite1hTokens = 1000`. With an `anthropic` price of
  $4 input and $5 write, the runner prices the writes at $0.008 for the 1-hour part plus $0.010 for the two 5-minute
  parts.

- **Fallbacks.** An OpenCode price with `CacheWrite` and no split costs the same as today. An `anthropic` price with an
  explicit `CacheWrite1h` (a test catalog via `pricing.New`) uses it instead of the derivation.

- Standard: `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs generate --check`.

## Risks

- **Double counting at approval.** If `Spent` were cleared in a later save than the checkpoint write, a crash between
  the two would count the spend in both. Clearing it in the same save that marks the gate approved prevents that. The
  restart test asserts the run total.
- **An older saved run.** A run saved before this change has no `spent`. It resumes with zero and counts from then on,
  the same undercount it has today. No migration is needed.
- **The 1-hour rate moves.** If Anthropic changes the 2× rule, the derivation is wrong until the code changes. The rule
  is one constant beside the provider check, and a published catalog field would override it.
- **In-flight loss on a crash.** `BeginWindow` replaces a saved `InFlight` on restart, so a turn that crashed mid-window
  loses its spend. That leak is outside this change. We would notice it as a gap between transcript totals and the run
  summary on a crashed run.

## TODO

### Phase 1: Keep the final gate's spend across restarts

Parallel: spend

Complexity: medium (the worker must route every gate spend path, both approval branches, and the run rollup through one
saved field without counting a round twice across resume)

Risk: low (a mistake changes a reported number, never a run's result, and fake-harness gate tests can restart a run and
compare totals exactly)

- [x] Save the final gate's spend on `GateState.Spent`: the `work` and `review` closures in `finalGate` add their window
      there instead of a local total. `approveFinalGate` reads it, gives it to the `final` checkpoint after a fix round,
      or folds it into the last checkpoint before the summary when the gate approves on its first review. It clears
      `Spent` in the save that marks the gate approved. `Run.Usage(scopeRun)` adds `Gate.Spent`. Cover a gate that stops
      on its round budget, resumes in a new runner, and approves, plus a first-review approval. Update the usage
      paragraph in `internal/orchestrate/doc.go` to say run usage also counts the final gate's spend not yet in a
      checkpoint.

### Phase 2: Price cache writes by lifetime

Parallel: spend

Complexity: low (one new token field parsed from a known JSON path, one subtraction in the runner delta, and an
`Estimate` signature change with a single production caller)

Risk: low (pricing affects reported cost only, and a fixture with known 5-minute and 1-hour splits fixes the expected
dollars)

- [x] Price Claude cache writes by lifetime: add `CacheWrite1hTokens` to `harness.Usage`, parse
      `cache_creation.ephemeral_1h_input_tokens` in the Claude ledger, and subtract it in the runner's delta. Add
      `CacheWrite1h` to `pricing.Price`, derive it as 2× input for `anthropic` prices that lack it, and change
      `Estimate` to take a `Tokens` struct that prices each part at its own rate with the existing fallbacks. Cover a
      mixed-lifetime JSONL fixture, a legacy line with no split, a non-Anthropic price, and an explicit catalog rate. In
      the usage paragraph of `internal/orchestrate/doc.go`, say a Claude 1-hour cache write is priced at its own rate.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
