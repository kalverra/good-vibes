# Phase 1: Phase 1: Record the time

## Done

### Task 1: Add `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage` and `ModelMS` and `CommandMS` to `harness.Usage`, with `Add`, `mergeLeafEntry`, `Record`, and `Empty` handling them and a recorder method that adds a gate's wall time from `lane.verifyAttempt`. Tests cover the rollup for run, phase, lane, and task scopes, in-flight windows, and loading a saved run from before the change. Docs: the `usage` field list in `docs/concepts/orchestrated-runs.md` and the `Time ledger` term in `GLOSSARY.md`.

- Added `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage`. `Add`, `mergeLeafEntry`, `Record`, and `Empty` handle all three, and a role entry keeps its own model and command time while a model entry stays time-free.
- Added `ModelMS` and `CommandMS` to `harness.Usage`, and made the runner's per-model delta subtract and sum both so a hosted ledger can report them.
- Added `recorder.RecordVerify` beside `RecordTurn` and wired `lane.verifyAttempt` to add the gate's wall time to the open window.
- Tests cover run, phase, lane, and task rollups, an in-flight gate window that saves and closes, an old saved run with no ledger fields, and the hosted usage delta.
- Docs: the `usage` field list and role split in `docs/concepts/orchestrated-runs.md`, plus the `Time ledger` term in `GLOSSARY.md`.

### Task 2: Add the optional `harness.CommandLog` interface and an OpenCode implementation, fill `ModelMS` and `CommandMS` in the OpenCode ledger, read the new command tail in `roleAdapter.usage`, and fold it into `Run.Commands` with normalization, `Kind`, `Check`, and the 30-entry cap. Begin by capturing a real `opencode session export` as a test fixture; if it carries no timing, stop and write that in the handoff. Tests cover merge, cap, an exact check match, a quick-form non-match, a changed ledger id, and a read error. Docs: the hosted-usage paragraph of `docs/concepts/orchestrated-runs.md`, and the `Run.Commands` field in `docs/reference/run-state.md`.

- Added `harness.CommandRun` and the optional `harness.CommandLog`, with `Result.Commands` carrying a turn's new shell commands.
- OpenCode now fills `ModelMS` and `CommandMS` from each message's stream and each shell tool's run, and returns shell commands in order from the same export.
- The runner returns only each turn's unseen command tail, resets its count on a new session or ledger id, and warns once on a read error.
- Added `Run.Commands` and `CommandStat`: commands merge by normalized text, classify as `test`, `build`, `lint`, or `other`, match a configured full check (never a `quick` form), and keep the 30 slowest.
- Tests cover a real export fixture, merge, the cap, exact check matching, quick-form non-matching, a changed ledger id, and a read error. Docs: the hosted-usage paragraph and the `Commands` section of `docs/reference/run-state.md`.

## Deviations

### Task 1

- The design said the final gate and the resync gate record `VerifyMS` through `lane.verifyAttempt`, but both call `verifyCommands` directly, and a resync runs with no open task window. I wired `verifyAttempt` only and corrected the design's approach and verification lines to match.
- The design said the runner's delta arithmetic needed no new code beyond the two fields. It needed the two fields subtracted into `spent`, summed into the turn total, and counted by `usageSpent`, because the delta is built field by field.
- The markdown gate flagged a duplicate heading in `docs/decisions/docs/fix-command.md`, so its second "Alternatives considered" section is now "Implementation alternatives". The lint gate also rewrote one assertion in `internal/templates/templates_test.go`.

### Task 2

- The design's risk said the export might not carry timing. A real capture does, so I replaced that risk with the confirmed message and tool fields.
- The captured export is trimmed to two assistant messages (about 16 KB) instead of the full 278 KB session. The field shapes and the real timings the test asserts are unchanged.
- OpenCode's adapter now holds a one-shot pending export, so `SessionUsage` and `SessionCommands` share one `opencode session export` call per turn instead of reading it twice.

## Open issues

### Task 1

- The final gate and the resync gate still record no `VerifyMS`. A resync has no open window to hold it, so Phase 2 should decide whether to open one or record gate time at the run scope.
- `ModelMS` and `CommandMS` stay zero until Task 2 fills them from the OpenCode ledger. The rollup and the runner delta are ready.
- None of `Add`, `Record`, or `mergeLeafEntry` floors a role's `ModelMS` or `CommandMS` against its `DurationMS`; the split-unknown and worker-other rules stay in Phase 2's `TimeLedger`.

### Task 2

- `Run.Commands` records commands from every hosted role, because `callHarness` folds each turn's result. Phase 2 should word duplicate rows for the run as a whole or filter to worker commands.
- The final gate and resync gate still record no `VerifyMS`, as Task 1 noted. A resync has no open window to hold it.
- Commands are saved with the lane's next save, not immediately after the turn. A hard kill before that save loses them, the same way it loses the open usage window.

## Next-phase notes

### Task 1

- `TimeLedger` can read `VerifyMS` from the total and `ModelMS`/`CommandMS` from `Roles["worker"]`; both are already rolled up at every scope.
- `Run.Commands` and the OpenCode `CommandLog` are still to come in Task 2, so the duplicate-work table has no input yet.
- The legacy-state test in `internal/orchestrate/state_test.go` is the guard for `resume` compatibility; add `Run.Commands` to it when Task 2 adds the field.

### Task 2

- `TimeLedger` has its inputs: `Usage.VerifyMS` on the total, `Usage.Roles["worker"].ModelMS` and `.CommandMS` for the worker split, and `Run.Commands` for the slowest-command and duplicate tables.
- Duplicate rows join `CommandStat.Check` to a gate check's `Name`; quick forms never set `Check`, so a narrow run is not a duplicate.
- `Run.Commands` is `omitempty`, and the legacy-state test in `internal/orchestrate/state_test.go` now asserts an old run loads and saves without it.
- Summary golden tests should add a run with commands only when Phase 2 writes the `## Where the time went` section; older goldens stay unchanged.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/areas/orchestration.txt`
- `docs/decisions/docs/fix-command.md`
- `docs/decisions/orchestration/done-file-turns.md`
- `docs/reference/run-state.md`
- `internal/harness/activity.go`
- `internal/harness/harness.go`
- `internal/harness/opencode.go`
- `internal/harness/opencode_activity.go`
- `internal/harness/opencode_ledger.go`
- `internal/harness/opencode_ledger_test.go`
- `internal/harness/testdata/opencode-export.json`
- `internal/orchestrate/commands.go`
- `internal/orchestrate/commands_internal_test.go`
- `internal/orchestrate/export_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/recorder.go`
- `internal/orchestrate/rollup_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/usage.go`
- `internal/orchestrate/usage_test.go`
- `internal/runner/runner.go`
- `internal/runner/usage_test.go`
- `internal/templates/templates_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 300ms, lint 9.9s, markdown 100ms, test 2m2.1s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
