# Phase 2: Phase 2: Price cache writes by lifetime

## Done

### Task 2: Price Claude cache writes by lifetime: add `CacheWrite1hTokens` to `harness.Usage`, parse `cache_creation.ephemeral_1h_input_tokens` in the Claude ledger, and subtract it in the runner's delta. Add `CacheWrite1h` to `pricing.Price`, derive it as 2× input for `anthropic` prices that lack it, and change `Estimate` to take a `Tokens` struct that prices each part at its own rate with the existing fallbacks. Cover a mixed-lifetime JSONL fixture, a legacy line with no split, a non-Anthropic price, and an explicit catalog rate. In the usage paragraph of `internal/orchestrate/doc.go`, say a Claude 1-hour cache write is priced at its own rate.

- `harness.Usage` carries `CacheWrite1hTokens`, the part of `CacheWriteTokens` written at the 1-hour lifetime. The Claude ledger parses `cache_creation.ephemeral_1h_input_tokens` and totals it per model; a legacy line without the nested object leaves it zero.
- The runner's turn delta subtracts the previous 1-hour total and prices the turn through `pricing.Price.Estimate`.
- `pricing.Price` gained `CacheWrite1h`, and `Estimate` now takes a `Tokens` struct. The 5-minute part prices at `CacheWrite`, the 1-hour part at `CacheWrite1h`, with the existing fallbacks down to input.
- A resolved `anthropic` price with no catalog 1-hour rate derives it as 2× input. An explicit rate from `pricing.New` wins; other providers keep the `CacheWrite` fallback.
- Updated the usage paragraph in `internal/orchestrate/doc.go` and regenerated `docs/reference/run-state.md`.
- Tests cover a mixed-lifetime Claude JSONL fixture, a legacy line with no split, the runner's per-turn 1-hour delta and estimate, a non-Anthropic price, and an explicit catalog rate.

## Deviations

### Task 2

- Phase 1's `GateState.Spent` tag used `json:"spent,omitempty"`, which modernize flags on a struct and which never omits a zero `Usage`. It is now `json:"spent,omitzero"`, and the design's approach line records that tag. The saved shape and behavior are otherwise unchanged.

## Open issues

None.

## Next-phase notes

### Task 2

- `orchestrate.Usage` still omits the 1-hour split on purpose: the cost is computed in the runner, and views keep showing `cache_write_tokens`. A later consumer that wants to re-price a saved run would need the split stored too.
- The derived Anthropic rate is one constant beside the provider check. A published models.dev field could replace it without changing `Estimate`.

## Files touched

- `docs/reference/run-state.md`
- `internal/harness/activity.go`
- `internal/harness/claude_ledger.go`
- `internal/harness/claude_ledger_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/state.go`
- `internal/pricing/pricing.go`
- `internal/pricing/pricing_test.go`
- `internal/runner/runner.go`
- `internal/runner/usage_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: gv-fix 1.2s, lint 7s, markdown 0s, test 23.9s, test-runs 1m38.9s, tidy 0s, docs 500ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
