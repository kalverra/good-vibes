# Phase 3: Phase 3: Two-column Master-Detail layout and Verify Gate roster card

## Done

### Task 5: Add `[V] Verify Gate` card, upgrade Worker card lines 3–4 (`doing` step and task/round context), and arrange Roster & Gates in a responsive multi-column grid sized to its container width, with render tests across narrow and wide widths.

- Added `renderVerifyCard(width int)` (`[V] Verify Gate`), `verifyCardState`, and `renderVerifyCardCheckRow` in `internal/tui/dashboard_render.go`, rendering verify state, failure budget (`fails N/M` when `verifyFails > 0`), and up to 3 check rows from `activeChecks()` (collapsing extra checks into `+N more`).
- Upgraded `cardBody` for `agent.index == 0` with `workerStepLine` (line 3: `Step: <doing>` or `<detail>`) and `workerContextLine` (line 4: `P<phase> T<task> · round X/Y` with `(fixing)` on rework, or `Final gate · <stage>` during Final Gate).
- Updated `renderAgents(width int)` and added `rosterCardsPerRow(width, count int)` to arrange Worker, Reviewers, `[V] Verify Gate`, and `[Σ] Gate Consensus` in a responsive multi-column grid sized to its container width.
- Added render tests `TestDashboardVerifyCardStatesAndCheckRows`, `TestDashboardWorkerCardLinesThreeAndFour`, and `TestDashboardRosterGridResponsiveWidths` in `internal/tui/tui_test.go`.

### Task 6: Switch `render()` Overview Mode to the 2-column Master-Detail split (Plan + Roster Grid + Event Log/Usage on left, full-height Live Inspector on right) with explicit row budgeting, update `1`–`9` to pin in place while `v` toggles Focus Mode and `j`/`k`/`f`/`u`/`esc` work in Overview Mode, keep `<80×20` compact degradation, and update/add `internal/tui` layout and interaction tests.

- Switched Overview Mode in `internal/tui/dashboard_render.go` (`render()`, `masterDetailWidths()`, `overviewBodyHeight()`, `renderMasterPane()`, `renderDetailPane()`, `renderInspectorPane()`) to the 2-column Master-Detail split (Plan + Lanes + Roster Grid + Event Log/Usage on the left ~55%, full-height Live Inspector on the right ~45%), preserving `<80×20` compact degradation (`renderCompact`, `renderCompactFocus`) and Focus Mode (`renderFocus`).
- Implemented explicit row budgeting in `renderMasterPane()` (with `windowPlanLines()` and `trimBlockLines()`), reserving minimum rows for Event Log/Usage, falling back to `renderCompactAgents()` when boxed cards exceed available vertical/horizontal room (e.g. `80×24` / `80×20`), and renaming the activity divider from `"Global Activity"` to `"Event Log"`.
- Updated `pinAgent()` and `handleKey()` in `internal/tui/dashboard.go` so `1`–`9` pins in place without leaving the current view mode, `v` toggles Focus Mode, `j`/`k`/`f`/`u` work in Overview Mode, and `esc` returns to Overview Mode (when in Focus Mode) and resumes auto-follow (`inspectorViewport()` updated to match `masterDetailWidths()` and `overviewBodyHeight()`).
- Updated affected `internal/tui/tui_test.go` assertions (`Event Log`, `1`–`9` in-place pinning, left-pane widths) and added `TestDashboardMasterDetailLayoutAndRowBudgeting` and `TestDashboardOverviewModeInteractions`.

## Deviations

### Task 5

- `rosterCardsPerRow` keeps 4-card rosters in 2 columns up to width `115` (and switches to up to 4 columns at `116+`) instead of switching at `96`: at `100` columns, 4 cards in 1 row yielded `24`-column cards that truncated `"reviewer 1 · claude · top"` and `"30 tok/s"`, breaking existing tests (`TestDashboardRendersRunningAgents`, `TestDashboardAccumulatesUsagePerAgent`).

### Task 6

- `renderFooter` omits `j/k scroll  ·  f follow` in Overview Mode when `PickPhases` or `Roster` is set so the roster notice (`agents are editable at each phase boundary` / `agents follow the saved phase roster`) fits within 120 columns without truncation (`TestDashboardFooterNamesRoster`).
- `renderMasterPane` falls back to `renderCompactAgents` at `80×24` and `80×20` when `leftWidth < 48` (where 1-column boxed cards take 24 lines) or when boxed cards would squeeze the active plan below 5 lines or clip Event Log/Usage.

## Open issues

### Task 5

- None.

### Task 6

- None.

## Next-phase notes

### Task 5

- `renderAgents(width)` now sizes its grid to the passed `width` and includes `[V] Verify Gate`, so the Master-Detail split can pass `leftWidth` directly and budget `lineCount(m.renderAgents(leftWidth))` when allocating `renderMasterPane` rows.

### Task 6

- Phase 4's footer keybinding pills (`dashHint` / `keyPillStyle`) should preserve the 120-column budget when `PickPhases` or `Roster` is active so `TestDashboardFooterNamesRoster` continues to pass.

## Files touched

- `internal/tui/dashboard.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 19.5s, test 1m33.7s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
