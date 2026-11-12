# Task 2

## Done

- Added `claudeAdapter.TurnEnded`, which reads the pinned session log and confirms a turn only when the newest
  assistant or user entry after the prompt time is an assistant message with `stop_reason: end_turn`.
- Orchestrated `claude` starts now pass `--disallowedTools` for `CronCreate`, `CronDelete`, `CronList`, `Monitor`, and
  `ScheduleWakeup`, so an `end_turn` record is final.
- Added a fixture derived from a real Claude Code session log and tests for a confirming `end_turn`, a later `user`
  entry, a later `tool_use`, no entry after the prompt, and a missing or empty pin.
- Replaced the OpenCode-only settle sentence in `docs/concepts/orchestrated-runs.md` with a per-harness table and
  corrected the design's Claude row to say "newest conversational entry".

## Deviations

- The design said the pinned log's "last entry" after the prompt time decides. A real log writes a `system`
  `turn_duration` entry and a `cost-state` entry after the `end_turn`, so the confirmer reads only assistant and user
  entries and skips sidechain entries. The design's Claude row and approach now say this.
- The task fixture is a fragment of a real session with message text and paths replaced; ids, timestamps, entry types,
  and trailing bookkeeping entries are the real ones.

## Open issues

- Every settle poll while idle rescans the whole Claude log. That is the same hot path OpenCode's `session export`
  already has, but Claude logs get large (the source session was 3.7 MB).
- A log line that is still being flushed is skipped, so confirmation waits for the next poll. That is the intended
  fallback, not an error.
- The disallowed tool names are pinned to the Claude Code 2.1.322 tool set. An unknown name is harmless to the CLI, but
  the list should be revisited when Claude Code renames or adds another self-wake tool.
- Hooks or skills can still fire after `end_turn` without a child process. The guard's 2s wake checks are the only
  defense there, which is the design's early-settle risk.

## Next-phase notes

- Warm Claude spares start through the same `harness.Starter`, so they get the disallowed tools without extra work.
- The turn confirmer path is unchanged from Task 1; another harness only needs to implement `harness.TurnEnder`.
- The captured fixture lives at `internal/harness/testdata/claude-session.jsonl`.
