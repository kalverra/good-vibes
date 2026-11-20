## Done

- Replaced header `Effort:` badge and phase-row `effort <badge>` tags in `internal/tui/form.go` with compact `c:<badge> r:<badge>` badges (`ratingBadges`, `ratingBadge`, `ratingBadgesText`), highlighting `high` in `warnStyle` and removing `(from change)` inheritance labels.
- Updated `renderPlan` in `internal/tui/form.go` via `renderPhaseRatingLine` to display the selected phase's `Complexity: <level> — <reason>` and `Risk: <level> — <reason>` lines directly above the task list, fitted to the pane width.
- Updated `PickOptions.ProfileName` comment in `internal/tui/picker.go` from `by effort` to `by rating`.
- Updated `internal/tui/tui_test.go` (`TestRoleFormRatingBadgesTone`, `TestRoleFormRatingRosterAndBadges`, `TestRoleFormStyleChangeUsesRatingRoster`) and added `TestRoleFormRenderPlanShowsPhaseRatingsAndReasons`.

## Deviations

- Kept `effortBadge` in `internal/tui/form.go` temporarily because `internal/tui/dashboard_render.go` still calls it until the next task updates the dashboard.

## Open issues

- `effortBadge` remains in `internal/tui/form.go` for `internal/tui/dashboard_render.go` and should be removed once the dashboard switches to `ratingBadges` (or in Phase 5 cleanup).

## Next-phase notes

- Task 9 can reuse `ratingBadges` / `ratingBadge` from `internal/tui/form.go` when updating `internal/tui/dashboard_render.go`.

## Commit

Show complexity and risk badges and reasons in start form

Users need to see each change's and phase's complexity and risk ratings on the start screen so they can judge why a phase received its worker, reviewers, and cadence before starting a run.
