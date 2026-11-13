# Task 4: Populate `Round` and `MaxRounds` on `runview.FinalGate` and expand active Final Gate stages in `renderFinalGate` with worker/reviewer context and live check badges; add `internal/runview` and `internal/tui` tests

## Done

- Added `Round` and `MaxRounds` fields to `runview.FinalGate` in `internal/runview/runview.go`, populated from `run.Gate.Round` and `finalMaxRoundsFor(cfg, run)` (saved `run.Final.MaxRounds` -> `cfg.Implement.Final.MaxRounds` -> `maxRoundsFor(cfg, run)`).
- Expanded active Final Gate stages (`verify`, `fix`, `review`) in `renderFinalGate` (`internal/tui/dashboard_render.go`) to display `(<stage> Round X/Y)` when `MaxRounds > 0`, aligned cost/duration columns, and a second `└─` detail line with worker/reviewer context chips and live check badges (`[✓ ...]`, `[↺ ...]`, `[✗ ...]`, `[<spinner> ...]`).
- Kept idle (`""`) and `approved` Final Gate stages on a single line (`▸ Final gate  (waiting)` / `✓ Final gate  (approved)`).
- Removed the unused `width` parameter from `taskStatusCell` in `internal/tui/dashboard_render.go` to clear the `unparam` lint finding.
- Added `TestFinalGatePopulatesRoundAndMaxRounds` in `internal/runview/runview_test.go` and `TestDashboardFinalGateExpandsActiveStages` in `internal/tui/tui_test.go`.

## Deviations

- Kept `"▸ Final gate"` (lowercase `g`) rather than `"▸ Final Gate"` to preserve existing test expectations (`TestDashboardPlanShowsCadenceAndFinalGate` and `TestDashboardPlanColumnAlignmentAndCostPrecision`), and omitted `Round X/Y` when `MaxRounds == 0` for the same reason.

## Open issues

- None.

## Next-phase notes

- Phase 3's Master-Detail layout and `[V] Verify Gate` card can reuse `renderFinalGate`, `finalGateChecks`, and `finalCheckBadge` as-is; note that active Final Gate rows now span 2 lines when budgeting `renderMasterPane` height.
