# Phase 2 handoff: Read harness session stores under the Herdr runner

## Done

- Added `Request.SessionPin` and the optional `harness.Ledger` interface. `claudeAdapter.Start` appends
  `--session-id <pin>` when a pin is set and leaves the argv untouched otherwise.
- `claudeAdapter.SessionUsage` globs Claude Code's project store for the pinned session log and its sub-agent logs,
  keeps the last usage per `message.id`, skips `<synthetic>`, and totals per model with no recorded cost. Fixture tests
  cover repeated ids, two models, a sub-agent file, a synthetic line, a half-written line, and a missing log.
- `opencodeAdapter.SessionUsage` runs `opencode session list --format json` in the worktree, exports the first (newest)
  session, and sums assistant messages per provider/model. A recorded message cost is kept; a model whose messages
  lack one is left unpriced. Fixture tests drive a fake CLI on `PATH` for two models, a missing cost, an empty list, and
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

## Deviations

- The `Ledger` contract originally said an empty session asks for the newest session in `dir`. Claude cannot do that:
  the pin is the only way to choose the right project log, so an empty pin returns an empty map. The interface comment
  and design now state that only a harness which can discover a session does so.
- OpenCode's exported message shape is accepted in both forms: older exports nest the message under `info`, newer ones
  keep `type`, `model`, `cost`, and `tokens` at the top level. The design only described the top-level shape.
- OpenCode token totals fold `reasoning` into output and add `cache.read`/`cache.write` into the inclusive input count,
  matching the existing `harness.Usage` contract. Its per-message costs are summed per model, so a model switch still
  bills each model at its own recorded rate.

## Open issues

- The price catalog is still the snapshot taken when `runOrchestrated` starts. A price refreshed on the start screen
  after that point does not reach the runner. The run always has the cached numbers, so this only makes spend slightly
  stale until the next run.
- OpenCode and Antigravity identify a session by discovery, not a pin. If another process runs the same harness in the
  run's worktree, or a fresh agent's session is not yet the newest, the first turn can bill the wrong session. The
  design accepts this because run worktrees are dedicated.
- OpenCode ledger reads call the CLI with `context.Background()` and no timeout. A hung `opencode` process would stall
  the turn instead of warning and falling back to time only.
- A pending turn settled by `resume` still records no usage. This is accepted for now because the pin lives only in the
  process that started the agent.

## Next-phase notes

- There is no phase 3 in the TODO. The remaining design work is the end-to-end verification: a two-task `runner =
  "herdr"` change per harness, checking the pause/telemetry strip, agent pills, `status --json`, and the run summary
  against Claude Code's `/cost`, `opencode session export`'s `info.cost`, and the Antigravity transcript totals.
- After that, write `closeout.md`. No new docs were added, so no `good-vibes docs index` run is needed.
- The fake-CLI OpenCode tests are Unix-only and skip on Windows; that is the same pattern as the other harness fakes.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `internal/harness/agy_ledger.go`
- `internal/harness/agy_ledger_test.go`
- `internal/harness/claude.go`
- `internal/harness/claude_ledger.go`
- `internal/harness/claude_ledger_test.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode_ledger.go`
- `internal/harness/opencode_ledger_test.go`
- `internal/runner/runner.go`
- `internal/runner/runner_test.go`
- `internal/runner/usage_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5, task-6
- Verify: verify passed: lint 1.4s, test 34.6s, docs 0s
- Rounds used: 1 of 2; verify failures: 0
