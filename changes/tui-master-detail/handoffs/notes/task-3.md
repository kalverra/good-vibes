# Task 3

## Done

- Added `fitInline` in `internal/tui/inline.go` and updated `renderTaskLine` in `internal/tui/dashboard_render.go` so completed and queued tasks collapse to one truncated inline-styled line while only the active task wraps and renders the pipeline below.
- Removed the 100-column cap (`min(width, 100)`) from `renderPlan` and `renderLanes` in `internal/tui/dashboard_render.go`.
- Added fixed-width right-aligned trailing columns (`planCostWidth = 7`, `planDurWidth = 7`, `planStatusWidth = 15`, `planCostDur`, `planTrailingCluster`) and applied them across `phaseCluster`, `renderTaskLine`, and `renderFinalGate`.
- Unified agent card cost formatting in `usageLine` onto `formatPlanCost` and removed the unused `formatCost` helper.
- Added render tests in `internal/tui/tui_test.go` covering single-line inline-styled task collapsing, full-width plan/lane rendering at 140 columns, vertical `│` column alignment across phases/tasks/gate, and unified `$0.79` precision across header, plan, and cards.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `planStatusWidth` is `15` (replacing `taskStatusWidth = 13`) so `"per-task review"` fits without shifting `cost │ duration` on phase lines; `planCostDur` and `planTrailingCluster` can be reused directly when expanding active Final Gate stages in Task 4.
