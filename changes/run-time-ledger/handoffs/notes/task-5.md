# Task 5

## Done

- `analyze`'s `TimingSummary` now carries `ModelMS`, `CommandMS`, and `Split`, filled from each checkpoint's worker role
  entry, so run, task, and phase summaries expose the worker split.
- The `Task time` line shows `worker 10m0s (model 5m0s · commands 2m30s · other 2m30s)` when every selected run recorded
  the split, and keeps today's whole-worker line otherwise.
- The new JSON fields are `omitempty`, so an old run's digest and the existing golden files stay byte-identical.
- Tests cover an all-split set, a mixed set that keeps the whole worker figure, and the rendered text line.
- Updated the `analyze` entry in `docs/reference/commands.md` and raised its line budget by two for the new sentence.

## Deviations

None.

## Open issues

- A mixed history keeps the whole worker figure, so one old run without split data hides the split for newer runs in the
  same window. `--since` can narrow the set, but the default view stays unsplit until every selected run records it.
- The model and command figures are independent medians, so their sum can exceed the worker median. The displayed
  worker-other residual then floors at zero, the same rule the summary's other bucket uses.

## Next-phase notes

- The digest's `timetable.runs`, `timetable.task`, `timetable.phases`, and `timetable.tasks` entries can now carry
  `model_ms`, `command_ms`, and `worker_split`; a reader should treat a missing `worker_split` as "no split".
- The text line only splits when `Task.Split` is true. That flag is false when any timed task sample lacks model or
  command time, including a batch or Claude run.
- Phase 3's `verifyHints` change is separate; the duplicate rows it measures already come from `Run.Commands` and the
  exact check match, not from this line.

## Commit

Split analyze task time by model and command

The task-time line showed one worker figure even though OpenCode now records model and command time, so a reader could
not tell where the worker spent its time. It splits only when every selected run recorded the split, because averaging
two harnesses would mislabel the unsplit time as worker other.
