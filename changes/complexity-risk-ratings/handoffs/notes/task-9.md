## Done

- Updated `renderHeader`, `renderFocusSummary`, `renderCompactPlan`, and `renderPhaseLine` in `internal/tui/dashboard_render.go` to render `c:<badge> r:<badge>` complexity and risk badges via `ratingBadges`, `ratingBadgesText`, `changeRatings`, and `phaseRatings`.
- Removed the legacy `changeEffort` helper from `internal/tui/dashboard_render.go` and `effortBadge` from `internal/tui/form.go`.
- Replaced `TestDashboardShowsEffortBadges` with `TestDashboardShowsRatingBadges` in `internal/tui/tui_test.go`, covering the dashboard header, focus summary, active phase header, and phase rows.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `internal/tui` no longer reads `Effort` or `EffortInherited` from `internal/runview`, so Phase 5 can remove the remaining legacy `Effort` fields and types cleanly.

## Commit

Show complexity and risk badges on TUI dashboard

The dashboard still rendered single-axis effort badges after the start screen and run view switched to separate complexity and risk ratings. Updating all four dashboard surfaces brings the live run UI in line with the two-axis rating model and removes the last TUI dependency on legacy effort fields.
