## Done

- Added `View.Ratings` (`change.Ratings`) populated via `change.EffectiveRatings(todo, meta)` in `internal/runview`.
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Phase` from each design phase with no inheritance (leaving lane-only phases unrated).
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Segment` with independent per-axis sharing via `sharedRating`.
- Updated the `parallel-change` fixture and added `runview` tests covering per-phase ratings, proposal fallback, lane-only phases, and independent per-axis segment sharing.

## Deviations

- Kept legacy `Effort`, `EffortInherited`, and `EffortReason` fields on `View`, `Phase`, and `Segment` alongside the new rating fields so `internal/feed`, `internal/watch`, `internal/cli`, and `internal/tui` continue compiling until their Phase 3 tasks and Phase 5 removal.

## Open issues

- `View.Effort`, `Phase.Effort*`, and `Segment.Effort*` remain in `internal/runview` for Phase 5 cleanup once all Phase 3 callers migrate to `Ratings` and per-axis fields.

## Next-phase notes

- Task 6 (`internal/feed`, `internal/herdr/mod`) and Task 7 (`internal/cli/change_cmds.go`, `internal/watch`, `internal/tui`) can now read `View.Ratings`, `Phase.Complexity`/`Risk` (+ reasons), and `Segment.Complexity`/`Risk` (+ reasons) directly from `internal/runview`.

## Commit

Expose complexity and risk ratings in runview

Surface per-axis complexity and risk ratings, reasons, and independent segment sharing in `internal/runview` so feed, CLI, watch, and TUI views can migrate off single-axis effort without breaking intermediate builds.
