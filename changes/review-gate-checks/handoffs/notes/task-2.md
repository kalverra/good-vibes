# Task 2

## Done

- Enforced `## Reviews` validation in [check.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/check/check.go): `designFindings` now reports syntax problems from `Reviews.Validate()` as `reviews` errors, `status: done` with open `## TODO` or `## Reviews` checkboxes as errors, and all-tasks-done with open `## Reviews` checkboxes (when not `status: done`) as warnings.
- Updated `implement.Inspect` and `implement.Prepare` via `allTasksDoneError` in [implement.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/implement/implement.go) so neither advises `good-vibes done` when `## Reviews` has open or malformed checkboxes, instead naming the open review count, next open review, and `--resume`.
- Enforced `run.Gate.Stage == orchestrate.GateStageApproved` in `cli.doneCmd` in [done.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/cli/done.go) unless `--force` is set.
- Added unit tests in [check_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/check/check_test.go), [implement_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/implement/implement_test.go), and [cli_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/cli/cli_test.go).

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `check.Change` emits a `Warn` (not `Error`) when all `## TODO` tasks are `[x]` and `## Reviews` has `[ ]` boxes while `status != done`, so `verify` gates during an active run will not fail prematurely while `good-vibes check` still surfaces open reviews.
