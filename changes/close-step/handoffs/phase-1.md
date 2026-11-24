# Phase 1: Phase 1: Report real task counts after an auto-close resume

## Done

### Task 1: Add a run test that resumes a run whose close already happened and expects the real `n/n tasks` in the done line and Done event; save the counts on `CloseState` in `autoClose` and have `complete` pass them to `finish`

- Added `TasksDone` and `TasksTotal` to `CloseState`, persisted as `tasks_done` and `tasks_total` with `omitempty`.
- `autoClose` saves `todo.Counts()` when it records a closed outcome, before the change folder is removed.
- `complete` passes those saved counts to `finish` when the run is already closed, so a resume reports the real `n/n`.
- Added `TestRunAutoCloseResumeReportsTaskCounts`, which kills a run after auto-close, resumes it, and asserts the done line and Done event carry `1/1 tasks`; it fails with `0/0` before the fix.
- Extended `TestCloseStateRoundTrip` to cover the new fields.

## Deviations

None.

## Open issues

### Task 1

A run saved before this change has no counts and still reports `0/0` once on resume, matching the design's risk note. Phase 2 must keep the `tasks_done` and `tasks_total` JSON names when moving the type into `closing.State`.

## Next-phase notes

### Task 1

The normal (non-resumed) path still reads counts through `taskCounts` in `complete`; the saved copy is for the already-closed shortcut only. Phase 3 can fold both reads once `autoClose` moves to `closing`.

## Files touched

- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 7.1s, test 1m7.3s, docs 1.6s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
