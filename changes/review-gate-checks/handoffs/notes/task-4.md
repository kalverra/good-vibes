# Task 4

## Done

- Added `ReviewsDone` and `ReviewsTotal` to `runview.View` in `internal/runview/runview.go`, populated from `design.Reviews()` when `## Reviews` is present.
- Updated `good-vibes status` in `internal/cli/change_cmds.go` to append `(reviews D/T)` or `(gate: unapproved)` in the summary table when reviews are open, and print `reviews: D/T passed` in `status <slug>` when `## Reviews` has items.
- Added unit tests `TestLoadReviewsCounts` in `internal/runview/runview_test.go` and `TestStatusShowsReviewCounts` in `internal/cli/cli_test.go`.
- Updated `docs/concepts/change-lifecycle.md`, `docs/concepts/orchestrated-runs.md`, and `docs/reference/commands.md` to document `## Reviews` checkboxes, lifecycle/gate enforcement, and `status` output.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
