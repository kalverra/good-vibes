# Task 4

## Done

- Added a `Time` block to the dashboard's Usage pane, above `Roles`, with one line per `BuildTimeLedger` bucket:
  duration, share, and a ten-cell bar.
- The block appears only when the run view's usage has a ledger field, so older runs keep their token, model, and role
  tables unchanged; it passes `Run.Commands` and `Run.CheckRows()` to the same function the summary uses and guards a
  nil run.
- Added frame tests for the plain, wide, and hosted layouts with ledger data, the same three layouts without it, and a
  unit test for the bar's rounding and clamping.
- Updated the `u` paragraph of `docs/concepts/orchestrated-runs.md` and raised its line budget by two for the new text.

## Deviations

- The task calls for golden-frame tests. The `internal/tui` suite has no golden-file harness; its layout tests render a
  frame and assert on it. The new tests do the same: they render each frame, find the `Time` header and `Roles` header,
  and check every bucket's exact duration, share, bar, and order. No new golden-file machinery was added.

## Open issues

- On an 80x24 terminal the Usage pane is capped at half the body height, so a run with six buckets can clip `Roles`
  below the pane. The existing cap protects the plan and roster; the Time block makes the pressure visible.
- The dashboard shows only the bucket rows; the slowest commands and duplicate-work bullets stay in `summary.md`.

## Next-phase notes

- `analyze` can read the split from `Usage.Roles["worker"].ModelMS` and `.CommandMS`; a zero pair means no split.
- The Time block calls `BuildTimeLedger` with the run view's usage and `Run.CheckRows()`, so a later view that wants
  duplicate rows in the dashboard can reuse the same inputs without recomputing the buckets.
- `timeShareBar` is a local helper in `dashboard_render.go`; a report or watch view that wants the same bar should move
  it beside the ledger type rather than copy it.

## Commit

Show time buckets in the dashboard usage pane

The Usage pane now answers where a run's active time went without opening summary.md. It reads the same ledger the
summary uses, so the two views cannot disagree, and it stays hidden for older runs that recorded no split.
