## Done

- Added `ModelMS`, `CommandMS`, and `VerifyMS` to `orchestrate.Usage`. `Add`, `mergeLeafEntry`, `Record`, and `Empty` handle all three, and a role entry keeps its own model and command time while a model entry stays time-free.
- Added `ModelMS` and `CommandMS` to `harness.Usage`, and made the runner's per-model delta subtract and sum both so a hosted ledger can report them.
- Added `recorder.RecordVerify` beside `RecordTurn` and wired `lane.verifyAttempt` to add the gate's wall time to the open window.
- Tests cover run, phase, lane, and task rollups, an in-flight gate window that saves and closes, an old saved run with no ledger fields, and the hosted usage delta.
- Docs: the `usage` field list and role split in `docs/concepts/orchestrated-runs.md`, plus the `Time ledger` term in `GLOSSARY.md`.

## Deviations

- The design said the final gate and the resync gate record `VerifyMS` through `lane.verifyAttempt`, but both call `verifyCommands` directly, and a resync runs with no open task window. I wired `verifyAttempt` only and corrected the design's approach and verification lines to match.
- The design said the runner's delta arithmetic needed no new code beyond the two fields. It needed the two fields subtracted into `spent`, summed into the turn total, and counted by `usageSpent`, because the delta is built field by field.
- The markdown gate flagged a duplicate heading in `docs/decisions/docs/fix-command.md`, so its second "Alternatives considered" section is now "Implementation alternatives". The lint gate also rewrote one assertion in `internal/templates/templates_test.go`.

## Open issues

- The final gate and the resync gate still record no `VerifyMS`. A resync has no open window to hold it, so Phase 2 should decide whether to open one or record gate time at the run scope.
- `ModelMS` and `CommandMS` stay zero until Task 2 fills them from the OpenCode ledger. The rollup and the runner delta are ready.
- None of `Add`, `Record`, or `mergeLeafEntry` floors a role's `ModelMS` or `CommandMS` against its `DurationMS`; the split-unknown and worker-other rules stay in Phase 2's `TimeLedger`.

## Next-phase notes

- `TimeLedger` can read `VerifyMS` from the total and `ModelMS`/`CommandMS` from `Roles["worker"]`; both are already rolled up at every scope.
- `Run.Commands` and the OpenCode `CommandLog` are still to come in Task 2, so the duplicate-work table has no input yet.
- The legacy-state test in `internal/orchestrate/state_test.go` is the guard for `resume` compatibility; add `Run.Commands` to it when Task 2 adds the field.

## Commit

Record model, command, and gate time in usage

The run view can only show where time went if usage keeps the split. Gate time lived only in check rows, so it could not join a task total or roll up.
