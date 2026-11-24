## Done

- Added `TasksDone` and `TasksTotal` to `CloseState`, persisted as `tasks_done` and `tasks_total` with `omitempty`.
- `autoClose` saves `todo.Counts()` when it records a closed outcome, before the change folder is removed.
- `complete` passes those saved counts to `finish` when the run is already closed, so a resume reports the real `n/n`.
- Added `TestRunAutoCloseResumeReportsTaskCounts`, which kills a run after auto-close, resumes it, and asserts the done line and Done event carry `1/1 tasks`; it fails with `0/0` before the fix.
- Extended `TestCloseStateRoundTrip` to cover the new fields.

## Deviations

None.

## Open issues

A run saved before this change has no counts and still reports `0/0` once on resume, matching the design's risk note. Phase 2 must keep the `tasks_done` and `tasks_total` JSON names when moving the type into `closing.State`.

## Next-phase notes

The normal (non-resumed) path still reads counts through `taskCounts` in `complete`; the saved copy is for the already-closed shortcut only. Phase 3 can fold both reads once `autoClose` moves to `closing`.

## Commit

Report real task counts after auto-close resume

A resume that found the close already done jumped straight to finish with 0/0, because the counts were read before the change folder disappeared and never saved.
