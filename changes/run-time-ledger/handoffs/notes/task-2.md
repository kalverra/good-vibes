## Done

- Added `harness.CommandRun` and the optional `harness.CommandLog`, with `Result.Commands` carrying a turn's new shell commands.
- OpenCode now fills `ModelMS` and `CommandMS` from each message's stream and each shell tool's run, and returns shell commands in order from the same export.
- The runner returns only each turn's unseen command tail, resets its count on a new session or ledger id, and warns once on a read error.
- Added `Run.Commands` and `CommandStat`: commands merge by normalized text, classify as `test`, `build`, `lint`, or `other`, match a configured full check (never a `quick` form), and keep the 30 slowest.
- Tests cover a real export fixture, merge, the cap, exact check matching, quick-form non-matching, a changed ledger id, and a read error. Docs: the hosted-usage paragraph and the `Commands` section of `docs/reference/run-state.md`.

## Deviations

- The design's risk said the export might not carry timing. A real capture does, so I replaced that risk with the confirmed message and tool fields.
- The captured export is trimmed to two assistant messages (about 16 KB) instead of the full 278 KB session. The field shapes and the real timings the test asserts are unchanged.
- OpenCode's adapter now holds a one-shot pending export, so `SessionUsage` and `SessionCommands` share one `opencode session export` call per turn instead of reading it twice.

## Open issues

- `Run.Commands` records commands from every hosted role, because `callHarness` folds each turn's result. Phase 2 should word duplicate rows for the run as a whole or filter to worker commands.
- The final gate and resync gate still record no `VerifyMS`, as Task 1 noted. A resync has no open window to hold it.
- Commands are saved with the lane's next save, not immediately after the turn. A hard kill before that save loses them, the same way it loses the open usage window.

## Next-phase notes

- `TimeLedger` has its inputs: `Usage.VerifyMS` on the total, `Usage.Roles["worker"].ModelMS` and `.CommandMS` for the worker split, and `Run.Commands` for the slowest-command and duplicate tables.
- Duplicate rows join `CommandStat.Check` to a gate check's `Name`; quick forms never set `Check`, so a narrow run is not a duplicate.
- `Run.Commands` is `omitempty`, and the legacy-state test in `internal/orchestrate/state_test.go` now asserts an old run loads and saves without it.
- Summary golden tests should add a run with commands only when Phase 2 writes the `## Where the time went` section; older goldens stay unchanged.

## Commit

Record hosted command time in the run ledger

A hosted OpenCode turn now splits its time into model and command parts and saves the shell commands it ran, so a later view can show where the time went instead of one worker number. The data comes from the export the adapter already reads.
