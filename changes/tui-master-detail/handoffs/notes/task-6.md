# Task 6: Master-Detail Overview Mode split and interaction updates

## Done

- Switched Overview Mode in `internal/tui/dashboard_render.go` (`render()`, `masterDetailWidths()`, `overviewBodyHeight()`, `renderMasterPane()`, `renderDetailPane()`, `renderInspectorPane()`) to the 2-column Master-Detail split (Plan + Lanes + Roster Grid + Event Log/Usage on the left ~55%, full-height Live Inspector on the right ~45%), preserving `<80×20` compact degradation (`renderCompact`, `renderCompactFocus`) and Focus Mode (`renderFocus`).
- Implemented explicit row budgeting in `renderMasterPane()` (with `windowPlanLines()` and `trimBlockLines()`), reserving minimum rows for Event Log/Usage, falling back to `renderCompactAgents()` when boxed cards exceed available vertical/horizontal room (e.g. `80×24` / `80×20`), and renaming the activity divider from `"Global Activity"` to `"Event Log"`.
- Updated `pinAgent()` and `handleKey()` in `internal/tui/dashboard.go` so `1`–`9` pins in place without leaving the current view mode, `v` toggles Focus Mode, `j`/`k`/`f`/`u` work in Overview Mode, and `esc` returns to Overview Mode (when in Focus Mode) and resumes auto-follow (`inspectorViewport()` updated to match `masterDetailWidths()` and `overviewBodyHeight()`).
- Updated affected `internal/tui/tui_test.go` assertions (`Event Log`, `1`–`9` in-place pinning, left-pane widths) and added `TestDashboardMasterDetailLayoutAndRowBudgeting` and `TestDashboardOverviewModeInteractions`.

## Deviations

- `renderFooter` omits `j/k scroll  ·  f follow` in Overview Mode when `PickPhases` or `Roster` is set so the roster notice (`agents are editable at each phase boundary` / `agents follow the saved phase roster`) fits within 120 columns without truncation (`TestDashboardFooterNamesRoster`).
- `renderMasterPane` falls back to `renderCompactAgents` at `80×24` and `80×20` when `leftWidth < 48` (where 1-column boxed cards take 24 lines) or when boxed cards would squeeze the active plan below 5 lines or clip Event Log/Usage.

## Open issues

- None.

## Next-phase notes

- Phase 4's footer keybinding pills (`dashHint` / `keyPillStyle`) should preserve the 120-column budget when `PickPhases` or `Roster` is active so `TestDashboardFooterNamesRoster` continues to pass.
