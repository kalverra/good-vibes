# Task 1: `implement.InspectResume` and `Brief.Focus`

## Done

- Added `implement.InspectResume` in `internal/implement/implement.go`, sharing validation and brief construction with `implement.Inspect` via `inspect(..., allowDone bool)`.
- When all TODO tasks are ticked, `InspectResume` returns a `Brief` with `Done == Total`, all `todo.Phases`, `Phase` set to the last phase with tasks (via `lastPhase`), and an empty `Next` task, while `Inspect` continues to return `allTasksDoneError`.
- Hardened `Brief.Focus(phase, task)` so out-of-range tasks clear `Next` instead of leaving a stale task from another phase, and missing phases fall back to the last phase when `Phases` or `Phase.Number` is unset while preserving populated briefs.
- Added `TestInspectResumeAllTasksDone` and `TestInspectResumeOpenTasksAndInvalid` in `internal/implement/implement_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `internal/cli/implement.go` (`chooseResume`) can now call `implement.InspectResume` instead of `implement.Inspect` when building the resume preview `Brief`.
