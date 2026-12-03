# Task 3

## Done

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

## Deviations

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

## Open issues

- There is no per-check gate-run counter. Once a later verify replaces a lane's rows, earlier runs of that check are
  gone, so `GateRuns` can understate the gate's real work. Recording a counter beside the check store would fix it.
- Commands are run-wide, so a reviewer's full check would also appear as duplicate work.
- The slowest-commands table trusts the saved order of `Run.Commands`. `mergeCommands` sorts on every turn, but a
  hand-edited or older state could be out of order.

## Next-phase notes

- The dashboard can call `orchestrate.BuildTimeLedger(run.Usage(scope), run.Commands, run.CheckRows())` from the same
  inputs the summary uses. `Buckets` includes the positive `Overlap` row last, and `OverlapMS` is nonzero only then.
- Bucket labels are unexported constants, so a view that needs to style or special-case a row should switch on the
  label text or ask for an exported predicate in this package.
- Golden summary files are untouched because `summaryDoneRun` and `summaryStoppedRun` record no ledger field.
- `analyze` can read the split from `Usage.Roles["worker"].ModelMS` and `.CommandMS`; a zero pair means no split.

## Commit

Show where a run's time went in the summary

The summary now splits active time into worker model, worker commands, worker other, gate checks, review, and other, and names commands that repeated a full check. The numbers come from the ledger fields recorded in the earlier phases, so a reader can see where the run spent its time and whether workers duplicated gate work.
