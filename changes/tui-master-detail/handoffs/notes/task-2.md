# Task 2

## Done

- Added `dashModel.activeChecks()` (`internal/tui/dashboard_events.go`) along with `laneChecksFor` and `hasRunningOrFailedCheck`, resolving check rows for Final Gate (`m.runView.Final.Checks` when `Stage != ""`), parallel running lanes (matching the focused agent's worktree first, then any running/failed lane), and sequential `m.checks` (plus `m.laneChecks` fallback).
- Added `verifyGateBlock` and check-row/tail formatters (`internal/tui/dashboard_render.go`), wired into `inspectorHeaderLines` so the Verification Gate block renders at the top of the Live Inspector whenever `m.stage == stageVerify` or any active check is `CheckRunning` or `CheckFailed`, showing status glyphs, elapsed/duration timings, log filenames, and up to `verifyTailMaxLines` (`6`) lines of failed check `Tail` output.
- Added unit tests in `internal/tui/tui_test.go` (`TestDashboardActiveChecksSequentialLaneAndFinalGate`, `TestLiveInspectorVerificationGateBlock`) covering sequential, lane, and final-gate `activeChecks()` precedence as well as Live Inspector rendering and clearing.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- `inspectorHeaderLines` now includes `verifyGateBlock` above the stream and `inspectorViewport`/`compactInspectorViewport` automatically account for its row count when computing stream scroll bounds; Phase 2's Master-Detail layout and `[V] Verify Gate` card can reuse `activeChecks()`, `hasRunningOrFailedCheck`, and `verifyCheckGlyph`/`verifyCheckTiming` directly.
