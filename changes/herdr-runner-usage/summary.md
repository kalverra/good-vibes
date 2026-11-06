---
slug: herdr-runner-usage
run: 20261106-204546-herdr-runner-usage
outcome: done
generated: 2026-11-06T21:26:39Z
---

# Run summary: herdr-runner-usage

## Outcome

- Status: done
- Branch: herdr-runner-usage
- Final verdict: opencode:top approved (blockers: 0, nits: 5)

## Totals

- Tasks: 6 of 6
- Phases: 2
- Checkpoints: 7
- Duration: 34m7s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: Turn results carry usage

Tasks:

- [x] Add `harness.Result.Usage` and `harness.Usage.CacheWriteTokens`. Fold a result's usage into the active window
      through a new `lane.recordUsage` that `logWriter.emit` also uses, with tests that a returned usage reaches
      `InFlight`, the role totals, and one `EventUsage`, and that headless turns are not counted twice.
- [x] Add `pricing.Price.Estimate` and thread `Prices *pricing.Catalog` from `implement` through `orchestrate.Options`
      to `herdrrunner.Options`, using the start screen's catalog or the cache, never the network.

Phase totals: 2 checkpoints, 9m50s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Read harness session stores under the Herdr runner

Tasks:

- [x] Add `Request.SessionPin` and the `harness.Ledger` interface. Make `claudeAdapter.Start` pass `--session-id` and
      implement `claudeAdapter.SessionUsage` over the session log and its sub-agent files, with fixture tests.
- [x] Implement `opencodeAdapter.SessionUsage` over `opencode session list` and `opencode session export`, summing
      assistant messages per model with their recorded costs, with a fake-CLI fixture test.
- [x] Implement `agyAdapter.SessionUsage` over `history.jsonl` and the conversation transcript, summing planner steps
      under an empty model key, with fixture tests.
- [x] Make `roleAdapter` pin a UUID on each new ledger-backed agent, read and price the per-turn delta after each
      prompted turn, and return it as `Result.Usage`. A cost the ledger recorded is used as given; only a missing cost
      is priced from the catalog, with the launched model standing in for an empty key. A changed ledger id resets the
      baseline. Cover deltas, resets, recorded versus priced cost, unknown prices, read errors, non-ledger adapters, and
      resume with runner tests. Docs: update the telemetry and limits sections of `docs/guides/herdr.md` and the usage
      accounting section of `docs/concepts/orchestrated-runs.md`.

Phase totals: 5 checkpoints, 24m17s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-3, task-4, task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

- Added `Request.SessionPin` and the optional `harness.Ledger` interface. `claudeAdapter.Start` appends
  `--session-id <pin>` when a pin is set and leaves the argv untouched otherwise.
- `claudeAdapter.SessionUsage` globs Claude Code's project store for the pinned session log and its sub-agent logs,
  keeps the last usage per `message.id`, skips `<synthetic>`, and totals per model with no recorded cost. Fixture tests
  cover repeated ids, two models, a sub-agent file, a synthetic line, a half-written line, and a missing log.
- `opencodeAdapter.SessionUsage` runs `opencode session list --format json` in the worktree, exports the first (newest)
  session, and sums assistant messages per provider/model. A recorded message cost is kept; a model whose messages lack
  one is left unpriced. Fixture tests drive a fake CLI on `PATH` for two models, a missing cost, an empty list, and
  failed list/export commands.
- `agyAdapter.SessionUsage` finds the newest `history.jsonl` entry for the worktree, prefers `transcript_full.jsonl`
  over `transcript.jsonl`, and sums `PLANNER_RESPONSE` steps under one empty model key. Fixture tests cover the newest
  workspace pick, several conversations, the truncated fallback, a missing index, and a missing transcript.
- `roleAdapter` now keeps a pin, launched model, ledger id, and per-model counted baseline. `ensure` pins a fresh UUID
  for every ledger-backed agent. `finish` (settled and blocked-after-prompt) reads `SessionUsage`, resets the baseline
  when the id changes, subtracts the previous totals, prices only unrecorded models, and returns the summed delta as
  `Result.Usage`. An empty model key prices at the launched model, a nil catalog leaves cost unknown, and a read error
  warns once and returns nil usage. `resume` returns nil usage because a new process has no pin.
- Runner tests cover per-turn deltas, a fresh agent's reset, a changed ledger id, recorded cost beating the catalog,
  mixed recorded/unrecorded models, the empty key, unknown prices, read errors, non-ledger adapters, blocked turns, and
  resume.
- Updated the telemetry and limits sections of `docs/guides/herdr.md` and the usage accounting section of
  `docs/concepts/orchestrated-runs.md`.
- `go test ./...`, `golangci-lint run` on the touched packages, and `good-vibes docs lint` pass.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open blockers: none

## Open nits

### final review

- `internal/runner/runner.go` `usage` short-circuits on `a.pin == ""`, so the `harness.Ledger` contract in
  `internal/harness/harness.go` that an empty session asks a discovering harness for the newest session is unreachable
  outside the harness tests. Either pass the empty pin for adapters that can discover, or drop that clause from the
  interface comment and design so the seam and its callers agree.
- `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` say a changed session id, including after a `/clear`,
  starts a new baseline. Claude's `SessionUsage` always returns the pin as the id, so a `/clear` is invisible there: if
  Claude starts a new session the pinned log stops growing and usage silently stops, and if it truncates the pinned log
  the next delta can go negative. Document the Claude limitation or reset to a fresh agent when the log stops growing.
- `internal/runner/runner.go` `usage` subtracts the previous per-model totals without guarding against a shrink; an
  OpenCode compaction or undo, or a transcript rewrite, under the same ledger id then reports negative tokens and cost.
  Clamp each model's delta at zero or reset the baseline when a total decreases.
- `internal/harness/opencode_ledger.go` `opencodeCommand` uses `context.Background()` with no timeout, so a hung
  `opencode session list`/`export` stalls the turn instead of falling back to active time only, contrary to the "a read
  error never fails the turn" contract. Give the reads a short timeout.
- no runner test exercises `CacheWriteTokens` from a ledger delta through `Price.Estimate`;
  `internal/runner/usage_test.go` deltas carry cache reads but never cache writes. Add one unrecorded-cost delta with
  cache-write tokens, as the phase-1 handoff note calls for.
- `internal/runner/runner.go` `usage` still returns nil on an empty `a.pin`, while `harness.Ledger` in
  `internal/harness/harness.go` says an empty session asks a discovering harness for the newest session. With the new
  `needsPin`/`handOff` flow the empty-pin path is now intentionally unreachable, so either drop that sentence from the
  interface comment and design or use it for OpenCode/Antigravity.
- `docs/guides/herdr.md` and `docs/concepts/orchestrated-runs.md` say a changed session id, including after a `/clear`,
  starts a new baseline. Claude's `SessionUsage` always returns the pin as the id, so a `/clear` is not detected there:
  if Claude starts a new session the pinned log stops growing and usage silently stops, and if it truncates the pinned
  log the next delta can go negative. Document the Claude case or reset to a fresh agent when the log stops growing.
- `internal/runner/runner.go` `usage` still subtracts the previous per-model totals without guarding against a shrink;
  an OpenCode compaction/undo or a transcript rewrite under the same ledger id then reports negative tokens and cost.
  Clamp each model's delta at zero or reset the baseline when a total decreases.
- `internal/harness/opencode_ledger.go` `opencodeCommand` still uses `context.Background()` with no timeout, so a hung
  `opencode session list` or `session export` stalls the turn instead of falling back to active time only. A short
  timeout keeps the "a read error never fails the turn" contract.
