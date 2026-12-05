# Task 2 note

## Done

- `harness.Usage` carries `CacheWrite1hTokens`, the part of `CacheWriteTokens` written at the 1-hour lifetime. The Claude ledger parses `cache_creation.ephemeral_1h_input_tokens` and totals it per model; a legacy line without the nested object leaves it zero.
- The runner's turn delta subtracts the previous 1-hour total and prices the turn through `pricing.Price.Estimate`.
- `pricing.Price` gained `CacheWrite1h`, and `Estimate` now takes a `Tokens` struct. The 5-minute part prices at `CacheWrite`, the 1-hour part at `CacheWrite1h`, with the existing fallbacks down to input.
- A resolved `anthropic` price with no catalog 1-hour rate derives it as 2× input. An explicit rate from `pricing.New` wins; other providers keep the `CacheWrite` fallback.
- Updated the usage paragraph in `internal/orchestrate/doc.go` and regenerated `docs/reference/run-state.md`.
- Tests cover a mixed-lifetime Claude JSONL fixture, a legacy line with no split, the runner's per-turn 1-hour delta and estimate, a non-Anthropic price, and an explicit catalog rate.

## Deviations

- Phase 1's `GateState.Spent` tag used `json:"spent,omitempty"`, which modernize flags on a struct and which never omits a zero `Usage`. It is now `json:"spent,omitzero"`, and the design's approach line records that tag. The saved shape and behavior are otherwise unchanged.

## Open issues

None.

## Next-phase notes

- `orchestrate.Usage` still omits the 1-hour split on purpose: the cost is computed in the runner, and views keep showing `cache_write_tokens`. A later consumer that wants to re-price a saved run would need the split stored too.
- The derived Anthropic rate is one constant beside the provider check. A published models.dev field could replace it without changing `Estimate`.

## Commit

feat(pricing): price cache writes by lifetime

Claude writes 1-hour cache entries at 2x input while models.dev publishes only the 5-minute rate, so every 1-hour write was undercharged. The ledger now carries the 1-hour count and the runner prices each lifetime at its own rate.
