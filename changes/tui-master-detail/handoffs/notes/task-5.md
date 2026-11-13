# Task 5

## Done

- Added `renderVerifyCard(width int)` (`[V] Verify Gate`), `verifyCardState`, and `renderVerifyCardCheckRow` in `internal/tui/dashboard_render.go`, rendering verify state, failure budget (`fails N/M` when `verifyFails > 0`), and up to 3 check rows from `activeChecks()` (collapsing extra checks into `+N more`).
- Upgraded `cardBody` for `agent.index == 0` with `workerStepLine` (line 3: `Step: <doing>` or `<detail>`) and `workerContextLine` (line 4: `P<phase> T<task> · round X/Y` with `(fixing)` on rework, or `Final gate · <stage>` during Final Gate).
- Updated `renderAgents(width int)` and added `rosterCardsPerRow(width, count int)` to arrange Worker, Reviewers, `[V] Verify Gate`, and `[Σ] Gate Consensus` in a responsive multi-column grid sized to its container width.
- Added render tests `TestDashboardVerifyCardStatesAndCheckRows`, `TestDashboardWorkerCardLinesThreeAndFour`, and `TestDashboardRosterGridResponsiveWidths` in `internal/tui/tui_test.go`.

## Deviations

- `rosterCardsPerRow` keeps 4-card rosters in 2 columns up to width `115` (and switches to up to 4 columns at `116+`) instead of switching at `96`: at `100` columns, 4 cards in 1 row yielded `24`-column cards that truncated `"reviewer 1 · claude · top"` and `"30 tok/s"`, breaking existing tests (`TestDashboardRendersRunningAgents`, `TestDashboardAccumulatesUsagePerAgent`).

## Open issues

- None.

## Next-phase notes

- `renderAgents(width)` now sizes its grid to the passed `width` and includes `[V] Verify Gate`, so the Master-Detail split can pass `leftWidth` directly and budget `lineCount(m.renderAgents(leftWidth))` when allocating `renderMasterPane` rows.
