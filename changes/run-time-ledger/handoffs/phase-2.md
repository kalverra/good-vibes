# Phase 2: Phase 2: Show the time

## Done

### Task 3: Add `TimeLedger` with the rows, `Overlap`, duplicate work, and the split-unknown label, then write the `## Where the time went` section of `summary.md` only when the run recorded any ledger field. Tests cover a full run, a run with no split, an overlap, an old run's unchanged golden file, and a table that sums to the Duration. Docs: the summary paragraph of `docs/concepts/orchestrated-runs.md`.

- Added `orchestrate.TimeLedger` and `BuildTimeLedger`: buckets for worker model, worker commands, worker other,
  gate checks, review, and other, with shares that add up to the run's Duration.
- Added the `Overlap` row and `OverlapMS` for parallel lanes, and the `Worker (split unknown)` row for a harness with no
  split.
- Added duplicate work by joining each `CommandStat.Check` to the run's surviving gate rows, with live gate runs, gate
  reuse, and command time kept apart.
- Added `Run.CheckRows` so a view can gather the sequential lane's, group lanes', and final gate's check rows.
- Wrote `## Where the time went` in `summary.md` after `## Totals`: bucket table, up to five slowest commands, and one
  bullet per duplicate. The section is absent when no ledger field was recorded.
- Updated the summary paragraph of `docs/concepts/orchestrated-runs.md` and raised its line budget for the new bullet.

### Task 4: Add the `Time` block to the dashboard's Usage view in the plain, wide, and hosted layouts, from the same function. Tests are golden frames with and without ledger data. Docs: the `u` paragraph of `docs/concepts/orchestrated-runs.md`.

- Added a `Time` block to the dashboard's Usage pane, above `Roles`, with one line per `BuildTimeLedger` bucket:
  duration, share, and a ten-cell bar.
- The block appears only when the run view's usage has a ledger field, so older runs keep their token, model, and role
  tables unchanged; it passes `Run.Commands` and `Run.CheckRows()` to the same function the summary uses and guards a
  nil run.
- Added frame tests for the plain, wide, and hosted layouts with ledger data, the same three layouts without it, and a
  unit test for the bar's rounding and clamping.
- Updated the `u` paragraph of `docs/concepts/orchestrated-runs.md` and raised its line budget by two for the new text.

### Task 5: Split `analyze`'s `Task time` worker figure into model, commands, and other for runs that recorded it, and leave the line alone for runs that did not. Tests cover a mixed set of runs. Docs: the `analyze` entry in `docs/reference/commands.md`.

- `analyze`'s `TimingSummary` now carries `ModelMS`, `CommandMS`, and `Split`, filled from each checkpoint's worker role
  entry, so run, task, and phase summaries expose the worker split.
- The `Task time` line shows `worker 10m0s (model 5m0s · commands 2m30s · other 2m30s)` when every selected run recorded
  the split, and keeps today's whole-worker line otherwise.
- The new JSON fields are `omitempty`, so an old run's digest and the existing golden files stay byte-identical.
- Tests cover an all-split set, a mixed set that keeps the whole worker figure, and the rendered text line.
- Updated the `analyze` entry in `docs/reference/commands.md` and raised its line budget by two for the new sentence.

## Deviations

### Task 3

- The design named a `TimeLedger(usage, commands, checks)` function. Go needs a type and a constructor under different
  names, so the result is `TimeLedger` and the pure function is `BuildTimeLedger`.
- The design said the overlap makes the table exceed the duration. The `Overlap` bucket is a positive row and the
  buckets still sum past `DurationMS`; `OverlapMS` and the summary note name the excess, so no row is negative. A reader
  reconciles `Duration = sum(buckets) - Overlap`. The design's sentence "so the table still adds up" reads as additive,
  but a negative row would contradict the verification line that forbids one.
- `Run.Commands` holds commands from every hosted role, not just the worker. Duplicate bullets therefore say
  "N runs" rather than "N worker runs", and the design example now says "runs".
- The run keeps only the last verify rows per lane plus the final gate's rows, so "the gate ran N times" counts the rows
  that survive, not every gate run in the run's history.

### Task 4

- The task calls for golden-frame tests. The `internal/tui` suite has no golden-file harness; its layout tests render a
  frame and assert on it. The new tests do the same: they render each frame, find the `Time` header and `Roles` header,
  and check every bucket's exact duration, share, bar, and order. No new golden-file machinery was added.

## Open issues

### Task 3

- There is no per-check gate-run counter. Once a later verify replaces a lane's rows, earlier runs of that check are
  gone, so `GateRuns` can understate the gate's real work. Recording a counter beside the check store would fix it.
- Commands are run-wide, so a reviewer's full check would also appear as duplicate work.
- The slowest-commands table trusts the saved order of `Run.Commands`. `mergeCommands` sorts on every turn, but a
  hand-edited or older state could be out of order.

### Task 4

- On an 80x24 terminal the Usage pane is capped at half the body height, so a run with six buckets can clip `Roles`
  below the pane. The existing cap protects the plan and roster; the Time block makes the pressure visible.
- The dashboard shows only the bucket rows; the slowest commands and duplicate-work bullets stay in `summary.md`.

### Task 5

- A mixed history keeps the whole worker figure, so one old run without split data hides the split for newer runs in the
  same window. `--since` can narrow the set, but the default view stays unsplit until every selected run records it.
- The model and command figures are independent medians, so their sum can exceed the worker median. The displayed
  worker-other residual then floors at zero, the same rule the summary's other bucket uses.

## Next-phase notes

### Task 3

- The dashboard can call `orchestrate.BuildTimeLedger(run.Usage(scope), run.Commands, run.CheckRows())` from the same
  inputs the summary uses. `Buckets` includes the positive `Overlap` row last, and `OverlapMS` is nonzero only then.
- Bucket labels are unexported constants, so a view that needs to style or special-case a row should switch on the
  label text or ask for an exported predicate in this package.
- Golden summary files are untouched because `summaryDoneRun` and `summaryStoppedRun` record no ledger field.
- `analyze` can read the split from `Usage.Roles["worker"].ModelMS` and `.CommandMS`; a zero pair means no split.

### Task 4

- `analyze` can read the split from `Usage.Roles["worker"].ModelMS` and `.CommandMS`; a zero pair means no split.
- The Time block calls `BuildTimeLedger` with the run view's usage and `Run.CheckRows()`, so a later view that wants
  duplicate rows in the dashboard can reuse the same inputs without recomputing the buckets.
- `timeShareBar` is a local helper in `dashboard_render.go`; a report or watch view that wants the same bar should move
  it beside the ledger type rather than copy it.

### Task 5

- The digest's `timetable.runs`, `timetable.task`, `timetable.phases`, and `timetable.tasks` entries can now carry
  `model_ms`, `command_ms`, and `worker_split`; a reader should treat a missing `worker_split` as "no split".
- The text line only splits when `Task.Split` is true. That flag is false when any timed task sample lacks model or
  command time, including a batch or Claude run.
- Phase 3's `verifyHints` change is separate; the duplicate rows it measures already come from `Run.Commands` and the
  exact check match, not from this line.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/analyze/text.go`
- `internal/analyze/timetable.go`
- `internal/analyze/timetable_test.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/time_ledger.go`
- `internal/orchestrate/time_ledger_test.go`
- `internal/orchestrate/usage.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: gv-fix changed: docs/reference/commands.md, lint 3.4s, markdown 0s, test 2m6.2s, tidy 0s, docs 200ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
