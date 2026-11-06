# Phase 1 handoff: Turn results carry usage

## Done

- Added `Usage *harness.Usage` to `harness.Result`. A headless adapter leaves it nil and keeps streaming usage through
  its narrator, so a turn is never counted twice.
- Added `CacheWriteTokens` to `harness.Usage` beside `CacheReadTokens`. It is part of `InputTokens` and only feeds
  pricing; `orchestrate.Usage` stays unchanged.
- Added `lane.recordUsage`, which folds one usage delta into the active window through `addRoleUsage` and publishes one
  `EventUsage`. `logWriter.emit` now calls it, and `callHarness` calls it for a non-nil `Result.Usage` after recording
  the turn's wall clock.
- Added `usage_result_internal_test.go`: a returned usage lands in `InFlight`, the role totals, and exactly one
  `EventUsage`; a streamed turn sends one `EventUsage` and lands once. The existing log writer test now also pins that a
  streamed delta reaches `InFlight` and the role totals.
- Added `pricing.Price.Estimate` with tests for all four rates, zero cache rates falling back to the input rate, and
  cache reads larger than input clamping fresh input to zero.
- Threaded `Prices *pricing.Catalog` from `implement` through `orchestrate.Options` and `lane` to `runner.Options`.
  `implement` takes `tui.Catalog.Prices()` and falls back to `c.cachedPrices()`; neither path touches the network.
- `go test ./...`, `golangci-lint run` on the touched packages, and `good-vibes docs lint` pass.

## Deviations

- The price catalog is snapshotted when `runOrchestrated` builds it, before the start screen can refresh prices. The
  initial catalog already carries the cached prices, so the run always has the cache's numbers, but a refresh while the
  picker or dashboard is open does not feed the run. Nothing reads `Prices` until phase 2, so this can be revisited then
  if refreshed prices should win.

## Open issues

- `runner.Options.Prices` is plumbed but unused until phase 2 prices ledger deltas. Nil still means tokens only.
- `CacheWriteTokens` exists only on `harness.Usage`; it is deliberately absent from `orchestrate.Usage`, so the runner
  must consume it while the delta is still a `harness.Usage` and before folding into the lane.
- The start-screen refresh gap above is the only known limitation of the price plumbing.

## Next-phase notes

- Phase 2 now has four tasks: the `SessionPin`/`Ledger` contract and the Claude store, OpenCode's `session list` and
  `session export`, Antigravity's history index and transcript, then the runner's per-turn delta pricing.
- `roleAdapter` still has no pin, model, ledger id, or counted baseline. Add them with the ledger work.
- When building a delta, keep `InputTokens` inclusive of both cache parts and carry `CacheWriteTokens` through to
  `Price.Estimate`. A ledger-recorded cost wins over an estimate, and `HasCost` is true only when every model in the
  delta has one.
- A changed ledger id from `SessionUsage` must reset the baseline before subtracting, and `resume` returns nil usage.
- Runner tests should use the fake host and a fake ledger adapter; the paid path stays offline via a fixture catalog.

## Files touched

- `internal/cli/implement.go`
- `internal/harness/activity.go`
- `internal/harness/harness.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/usage_result_internal_test.go`
- `internal/pricing/pricing.go`
- `internal/pricing/pricing_test.go`
- `internal/runner/runner.go`
- `internal/tui/catalog.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 1.4s, test 34.9s; skipped: docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
