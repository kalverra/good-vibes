# Phase 1: Phase 1: Settle on the harness's own turn-end record

## Done

### Task 1: Add `harness.TurnEnder` and an OpenCode implementation that confirms a turn from its `idle` record and final `finish: stop` after the prompt time. Teach `settleGuard` a per-agent confirmer and the 2s confirmed window, with the 15s window as fallback, and register the confirmer from `roleAdapter` before each prompt. Test the guard's windows, wakes, processes, and blocked states with fakes, and the OpenCode confirmer against fixture exports. Docs: the settle paragraph in `docs/concepts/orchestrated-runs.md`.

- Added `harness.TurnEnder` and an OpenCode implementation that confirms a turn from the newest exported session: an
  `idle` message after the prompt time with `outcome: succeeded`, after an assistant message with `finish: stop`.
- Shared OpenCode's session lookup between `SessionUsage` and `TurnEnded`, and read both the older nested `info` export
  shape and the newer top-level shape.
- Taught `settleGuard` a per-agent confirmer, a 2s confirmed window, and the 15s fallback. A wake restarts the settle,
  new processes hold the turn in either window, and blocked returns at once. A record read error warns once and leaves
  that agent on the fallback window for the run.
- Registered the confirmer from `roleAdapter` before each prompt with the agent name, worktree, session pin, and send
  time.
- Tested the guard with fake hosts, confirmer, and process tables; tested registration through `roleAdapter`; tested the
  OpenCode confirmer against fixture exports.
- Added the settle paragraph to `docs/concepts/orchestrated-runs.md` and corrected the related Herdr guide section.

### Task 2: Add the Claude Code confirmer from the pinned session log's `end_turn` entry, and add Claude's self-wake tools to the disallowed list in the orchestrated start command. Test against a fixture log captured from a real session. Docs: the per-harness table in `docs/concepts/orchestrated-runs.md`.

- Added `claudeAdapter.TurnEnded`, which reads the pinned session log and confirms a turn only when the newest
  assistant or user entry after the prompt time is an assistant message with `stop_reason: end_turn`.
- Orchestrated `claude` starts now pass `--disallowedTools` for `CronCreate`, `CronDelete`, `CronList`, `Monitor`, and
  `ScheduleWakeup`, so an `end_turn` record is final.
- Added a fixture derived from a real Claude Code session log and tests for a confirming `end_turn`, a later `user`
  entry, a later `tool_use`, no entry after the prompt, and a missing or empty pin.
- Replaced the OpenCode-only settle sentence in `docs/concepts/orchestrated-runs.md` with a per-harness table and
  corrected the design's Claude row to say "newest conversational entry".

## Deviations

### Task 1

- The concept doc had no existing settle paragraph, so the new one went in the Runners section after agent names.
- `docs/guides/herdr.md` also described every turn as costing 15s, so its quiet-window section was updated to name the 2s
  confirmed window and the fallback.

### Task 2

- The design said the pinned log's "last entry" after the prompt time decides. A real log writes a `system`
  `turn_duration` entry and a `cost-state` entry after the `end_turn`, so the confirmer reads only assistant and user
  entries and skips sidechain entries. The design's Claude row and approach now say this.
- The task fixture is a fragment of a real session with message text and paths replaced; ids, timestamps, entry types,
  and trailing bookkeeping entries are the real ones.

## Open issues

### Task 1

- OpenCode ignores the session pin and reads the newest session for the worktree. If a warm spare creates a session
  before its first prompt, both the ledger and the confirmer read the spare's session. Confirm this against a real spare
  before relying on OpenCode warm starts.
- The OpenCode lookup still trusts `session list` to put the newest session first; the confirmer and ledger share that
  assumption.
- The confirmer runs `opencode session export` on every settle poll while idle and unconfirmed, once a second by
  default. That is the designed behavior, but it makes the export command part of the hot path.
- A single record read error permanently disables confirmation for that agent for the rest of the run, per the design.

### Task 2

- Every settle poll while idle rescans the whole Claude log. That is the same hot path OpenCode's `session export`
  already has, but Claude logs get large (the source session was 3.7 MB).
- A log line that is still being flushed is skipped, so confirmation waits for the next poll. That is the intended
  fallback, not an error.
- The disallowed tool names are pinned to the Claude Code 2.1.322 tool set. An unknown name is harmless to the CLI, but
  the list should be revisited when Claude Code renames or adds another self-wake tool.
- Hooks or skills can still fire after `end_turn` without a child process. The guard's 2s wake checks are the only
  defense there, which is the design's early-settle risk.

## Next-phase notes

### Task 1

- `coreHost.registerTurn` and the `turnRegistrar` seam already let a caller register a confirmer; warm adoption needs no
  new settle plumbing.
- When warming an OpenCode spare, keep it from creating a session before the first prompt or make the ledger and
  confirmer read by pin. This is the design's newest-session risk.
- A later Claude confirmer can reuse the same guard path; only its start command's disallowed self-wake tools are still
  outstanding.

### Task 2

- Warm Claude spares start through the same `harness.Starter`, so they get the disallowed tools without extra work.
- The turn confirmer path is unchanged from Task 1; another harness only needs to implement `harness.TurnEnder`.
- The captured fixture lives at `internal/harness/testdata/claude-session.jsonl`.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `internal/harness/claude.go`
- `internal/harness/claude_ledger.go`
- `internal/harness/claude_ledger_test.go`
- `internal/harness/harness.go`
- `internal/harness/harness_test.go`
- `internal/harness/opencode_ledger.go`
- `internal/harness/opencode_ledger_test.go`
- `internal/harness/testdata/claude-session.jsonl`
- `internal/runner/core.go`
- `internal/runner/runner.go`
- `internal/runner/settle.go`
- `internal/runner/settle_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 5.1s, test 40.4s, docs 400ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
