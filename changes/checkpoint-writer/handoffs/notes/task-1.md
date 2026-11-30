# Task 1: The Checkpoint module, with the lane's writers

## Done

- Added `internal/orchestrate/checkpoint.go` with `checkpointKind`, `checkpointWrite`, the `kindRules` table, `lane.checkpoint`, and the moved `checkpointRef`.
- Moved `approve` (task kind) and `checkpointPhaseFix` (phase-fix kind) onto the module; both keep their own design ticking, session clearing, save, report, and event work.
- Added `checkpoint_internal_test.go` with table rows for a run-lane task, a group-lane task, a phase fix, and the snapshot failure case, asserting refs, records, step, usage, forecast, and commit calls.

## Deviations

None. The full `checkpointKind` constant list is in place, but `kindRules` holds only the task and phase-fix rows this task moves; later tasks add the rest.

## Open issues

- The replace path (handoff/summary) is implemented in `lane.checkpoint` but has no kind rule yet. It reuses the last ref and message, skips the phase check when `Phase.Number` is zero, keeps the old usage, and updates only Commit and Tree.
- `kindRule.rollback` is implemented for appended records only. The close kind is its only planned user.

## Next-phase notes

- Handoff should add a `kindHandoff` rule with `replace: true`, `usage: usageNone`, `forecast: true`, and `commit: true`. A handoff on another phase must return the zero checkpoint and no error.
- The snapshot failure row pins that a failed write leaves the step, the record list, the open usage window, and the forecast untouched.
- The group-lane row builds its store over `Run.Group.Lanes[0]`, so `lane.cur()` points into the run record and the ref carries `p<phase>`.

## Commit

Route lane checkpoints through one writer

Task approvals and phase fixes had copied the same snapshot, step, usage, forecast, and commit sequence in two places. The new module keeps those rules in one table so later checkpoint kinds share the same order and drift stays visible.
