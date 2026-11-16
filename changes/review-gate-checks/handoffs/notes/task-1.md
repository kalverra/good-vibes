# Task 1

## Done

- Added `## Reviews` parsing and validation in [reviews.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/reviews.go) (`ParseReviews`, `Counts`, `Next`, `Validate`, and `Design.Reviews()` in [design.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/design.go)), returning `0/0` and no validation problems when `## Reviews` is absent.
- Added binary-owned review checklist helpers (`PhaseReviewScope`, `FinalReviewScope`, `ReviewItemText`, `SyncReviews`, `SetReviewerDone`, `SetReviewDone`, `ResetReviews`) and updated `TrimDesign` to drop `## Reviews` alongside `## TODO`.
- Added `RevertReviewTicks` and wired it into `RevertTicks` in [todo.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/todo.go) so agent additions, removals, or checkbox edits in `## Reviews` are reverted before verification.
- Updated `Store.Done` in [done.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/done.go) to refuse closing when `## Reviews` has open checkboxes unless `opts.Force` is true.
- Added unit tests in [reviews_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/reviews_test.go) and [done_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/done_test.go).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `ParseReviews` records syntax problems inside `## Reviews` (non-checkbox lines or unexpected headings) on `Reviews.Validate()` rather than failing `ParseReviews`, so `check.Change` can report every malformed line and `Store.Done` can still inspect valid checkboxes.
- `RevertTicks` now protects both `## TODO` and `## Reviews` in one call, so existing `afterTurn` / `checkReviewTree` callers automatically revert `## Reviews` edits.
