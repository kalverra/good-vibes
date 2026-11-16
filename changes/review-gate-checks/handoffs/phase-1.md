# Phase 1: Phase 1: Review checklist grammar, guards, and `done`/`check`/`implement` enforcement

## Done

### Task 1: Add `## Reviews` parsing, sync/tick/reset helpers, and `RevertTicks` protection in `internal/change`, and enforce passing review checkboxes in `change.Store.Done` (with `--force` bypass) and unit tests.

- Added `## Reviews` parsing and validation in [reviews.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/reviews.go) (`ParseReviews`, `Counts`, `Next`, `Validate`, and `Design.Reviews()` in [design.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/design.go)), returning `0/0` and no validation problems when `## Reviews` is absent.
- Added binary-owned review checklist helpers (`PhaseReviewScope`, `FinalReviewScope`, `ReviewItemText`, `SyncReviews`, `SetReviewerDone`, `SetReviewDone`, `ResetReviews`) and updated `TrimDesign` to drop `## Reviews` alongside `## TODO`.
- Added `RevertReviewTicks` and wired it into `RevertTicks` in [todo.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/todo.go) so agent additions, removals, or checkbox edits in `## Reviews` are reverted before verification.
- Updated `Store.Done` in [done.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/done.go) to refuse closing when `## Reviews` has open checkboxes unless `opts.Force` is true.
- Added unit tests in [reviews_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/reviews_test.go) and [done_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/change/done_test.go).

### Task 2: Enforce review checklist validation in `internal/check` (syntax errors, `status: done` errors, open-review warnings), block `implement.Inspect` from advising `good-vibes done` while reviews are open, and enforce `run.Gate.Stage == GateStageApproved` in `cli.doneCmd`, with tests.

- Enforced `## Reviews` validation in [check.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/check/check.go): `designFindings` now reports syntax problems from `Reviews.Validate()` as `reviews` errors, `status: done` with open `## TODO` or `## Reviews` checkboxes as errors, and all-tasks-done with open `## Reviews` checkboxes (when not `status: done`) as warnings.
- Updated `implement.Inspect` and `implement.Prepare` via `allTasksDoneError` in [implement.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/implement/implement.go) so neither advises `good-vibes done` when `## Reviews` has open or malformed checkboxes, instead naming the open review count, next open review, and `--resume`.
- Enforced `run.Gate.Stage == orchestrate.GateStageApproved` in `cli.doneCmd` in [done.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/cli/done.go) unless `--force` is set.
- Added unit tests in [check_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/check/check_test.go), [implement_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/implement/implement_test.go), and [cli_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/review-gate-checks/internal/cli/cli_test.go).

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

- `ParseReviews` records syntax problems inside `## Reviews` (non-checkbox lines or unexpected headings) on `Reviews.Validate()` rather than failing `ParseReviews`, so `check.Change` can report every malformed line and `Store.Done` can still inspect valid checkboxes.
- `RevertTicks` now protects both `## TODO` and `## Reviews` in one call, so existing `afterTurn` / `checkReviewTree` callers automatically revert `## Reviews` edits.

### Task 2

- `check.Change` emits a `Warn` (not `Error`) when all `## TODO` tasks are `[x]` and `## Reviews` has `[ ]` boxes while `status != done`, so `verify` gates during an active run will not fail prematurely while `good-vibes check` still surfaces open reviews.

## Files touched

- `internal/change/design.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/reviews.go`
- `internal/change/reviews_test.go`
- `internal/change/todo.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/implement/implement.go`
- `internal/implement/implement_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 5.9s, test 34.9s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
