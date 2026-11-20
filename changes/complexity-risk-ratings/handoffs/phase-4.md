# Phase 4: Phase 4: Show complexity, risk, and phase reasons in TUI start screen and dashboard

## Done

### Task 8: Update `internal/tui/form.go` and `internal/tui/picker.go` to render complexity/risk badges on the header and phase rows and display the selected phase's `Complexity` and `Risk` reasons in the detail pane (`renderPlan`), updating `tui` tests.

- Replaced header `Effort:` badge and phase-row `effort <badge>` tags in `internal/tui/form.go` with compact `c:<badge> r:<badge>` badges (`ratingBadges`, `ratingBadge`, `ratingBadgesText`), highlighting `high` in `warnStyle` and removing `(from change)` inheritance labels.
- Updated `renderPlan` in `internal/tui/form.go` via `renderPhaseRatingLine` to display the selected phase's `Complexity: <level> — <reason>` and `Risk: <level> — <reason>` lines directly above the task list, fitted to the pane width.
- Updated `PickOptions.ProfileName` comment in `internal/tui/picker.go` from `by effort` to `by rating`.
- Updated `internal/tui/tui_test.go` (`TestRoleFormRatingBadgesTone`, `TestRoleFormRatingRosterAndBadges`, `TestRoleFormStyleChangeUsesRatingRoster`) and added `TestRoleFormRenderPlanShowsPhaseRatingsAndReasons`.

### Task 9: Update `internal/tui/dashboard_render.go` to display complexity and risk badges on the dashboard header, focus summary, active phase header, and phase rows, with dashboard rendering tests.

- Updated `renderHeader`, `renderFocusSummary`, `renderCompactPlan`, and `renderPhaseLine` in `internal/tui/dashboard_render.go` to render `c:<badge> r:<badge>` complexity and risk badges via `ratingBadges`, `ratingBadgesText`, `changeRatings`, and `phaseRatings`.
- Removed the legacy `changeEffort` helper from `internal/tui/dashboard_render.go` and `effortBadge` from `internal/tui/form.go`.
- Replaced `TestDashboardShowsEffortBadges` with `TestDashboardShowsRatingBadges` in `internal/tui/tui_test.go`, covering the dashboard header, focus summary, active phase header, and phase rows.

## Deviations

### Task 8

- Kept `effortBadge` in `internal/tui/form.go` temporarily because `internal/tui/dashboard_render.go` still calls it until the next task updates the dashboard.

## Open issues

### Task 8

- `effortBadge` remains in `internal/tui/form.go` for `internal/tui/dashboard_render.go` and should be removed once the dashboard switches to `ratingBadges` (or in Phase 5 cleanup).

## Next-phase notes

### Task 8

- Task 9 can reuse `ratingBadges` / `ratingBadge` from `internal/tui/form.go` when updating `internal/tui/dashboard_render.go`.

### Task 9

- `internal/tui` no longer reads `Effort` or `EffortInherited` from `internal/runview`, so Phase 5 can remove the remaining legacy `Effort` fields and types cleanly.

## Files touched

- `internal/tui/dashboard_render.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-8, task-9
- Verify: verify passed: lint 6.5s, test 2m18.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
