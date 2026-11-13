# Phase 2: Phase 2: Progressive plan disclosure, tabular columns, and active Final Gate

## Done

### Task 3: Collapse completed and queued tasks to one truncated inline-styled line, remove the 100-column plan cap, align phase/task/gate cost and duration columns to fixed widths, and unify cost precision (`formatPlanCost`) across header, plan, and cards, with render tests.

- Added `fitInline` in `internal/tui/inline.go` and updated `renderTaskLine` in `internal/tui/dashboard_render.go` so completed and queued tasks collapse to one truncated inline-styled line while only the active task wraps and renders the pipeline below.
- Removed the 100-column cap (`min(width, 100)`) from `renderPlan` and `renderLanes` in `internal/tui/dashboard_render.go`.
- Added fixed-width right-aligned trailing columns (`planCostWidth = 7`, `planDurWidth = 7`, `planStatusWidth = 15`, `planCostDur`, `planTrailingCluster`) and applied them across `phaseCluster`, `renderTaskLine`, and `renderFinalGate`.
- Unified agent card cost formatting in `usageLine` onto `formatPlanCost` and removed the unused `formatCost` helper.
- Added render tests in `internal/tui/tui_test.go` covering single-line inline-styled task collapsing, full-width plan/lane rendering at 140 columns, vertical `│` column alignment across phases/tasks/gate, and unified `$0.79` precision across header, plan, and cards.

### Task 4: Populate `Round` and `MaxRounds` on `runview.FinalGate` and expand active Final Gate stages in `renderFinalGate` with worker/reviewer context and live check badges; add `internal/runview` and `internal/tui` tests.

- Added `Round` and `MaxRounds` fields to `runview.FinalGate` in `internal/runview/runview.go`, populated from `run.Gate.Round` and `finalMaxRoundsFor(cfg, run)` (saved `run.Final.MaxRounds` -> `cfg.Implement.Final.MaxRounds` -> `maxRoundsFor(cfg, run)`).
- Expanded active Final Gate stages (`verify`, `fix`, `review`) in `renderFinalGate` (`internal/tui/dashboard_render.go`) to display `(<stage> Round X/Y)` when `MaxRounds > 0`, aligned cost/duration columns, and a second `└─` detail line with worker/reviewer context chips and live check badges (`[✓ ...]`, `[↺ ...]`, `[✗ ...]`, `[<spinner> ...]`).
- Kept idle (`""`) and `approved` Final Gate stages on a single line (`▸ Final gate  (waiting)` / `✓ Final gate  (approved)`).
- Removed the unused `width` parameter from `taskStatusCell` in `internal/tui/dashboard_render.go` to clear the `unparam` lint finding.
- Added `TestFinalGatePopulatesRoundAndMaxRounds` in `internal/runview/runview_test.go` and `TestDashboardFinalGateExpandsActiveStages` in `internal/tui/tui_test.go`.

## Deviations

### Task 4

- Kept `"▸ Final gate"` (lowercase `g`) rather than `"▸ Final Gate"` to preserve existing test expectations (`TestDashboardPlanShowsCadenceAndFinalGate` and `TestDashboardPlanColumnAlignmentAndCostPrecision`), and omitted `Round X/Y` when `MaxRounds == 0` for the same reason.

## Open issues

### Task 4

- None.

## Next-phase notes

### Task 3

- `planStatusWidth` is `15` (replacing `taskStatusWidth = 13`) so `"per-task review"` fits without shifting `cost │ duration` on phase lines; `planCostDur` and `planTrailingCluster` can be reused directly when expanding active Final Gate stages in Task 4.

### Task 4

- Phase 3's Master-Detail layout and `[V] Verify Gate` card can reuse `renderFinalGate`, `finalGateChecks`, and `finalCheckBadge` as-is; note that active Final Gate rows now span 2 lines when budgeting `renderMasterPane` height.

## Files touched

- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/inline.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: lint 12.2s, test 1m12.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
