# Phase 1: Phase 1: Clean Event Log and chronological Live Inspector

## Done

### Task 1: Filter `m.logs` to lifecycle transitions, runner notes, and errors; replace `agentInspector`'s split buffers with a chronological `entries` ring buffer that cleans and coalesces fragmented `NoteText` tokens; add unit tests in `internal/tui` covering noise filtering, chronological interleaving, and fragment cleanup.

- Filtered `EventLog` in `dashModel.apply` (`internal/tui/dashboard_events.go`) so `m.pushNote` only records runner diagnostics (`event.AgentRole.IsZero()`) and agent errors (`harness.NoteError`), keeping `m.logs` focused on lifecycle transitions, runner notes, and errors.
- Replaced `agentInspector`'s split `tools` and `thoughts` fields (`internal/tui/dashboard.go`) with a single chronological `entries` ring buffer (`inspectorEntryLimit = 300`) supporting `entryTool`, `entryThought`, and `entryError`.
- Added `cleanThoughtFragment` and `addThought` coalescing (up to `inspectorThoughtWrapCap = 240` runes unless sentence/line punctuation or a non-thought entry intervenes) to drop punctuation/bullet-only streaming tokens and merge fragmented `NoteText` tokens.
- Updated `inspectorStream` (`internal/tui/dashboard_render.go`) to render `entries` in chronological arrival order using `toolBadge` for tool actions, `failStyle` for errors, and `italicStyle` with `› ` prefixes for thoughts.
- Updated affected `internal/tui/tui_test.go` assertions and added unit tests (`TestDashboardLogsFilterAgentNoise`, `TestAgentInspectorChronologicalInterleaving`, `TestAgentInspectorCleansAndCoalescesFragments`).

### Task 2: Add `activeChecks()` and render a Verification Gate block in the Live Inspector showing running checks and failed check `Tail` output, with unit tests for sequential, lane, and final-gate checks.

- Added `dashModel.activeChecks()` (`internal/tui/dashboard_events.go`) along with `laneChecksFor` and `hasRunningOrFailedCheck`, resolving check rows for Final Gate (`m.runView.Final.Checks` when `Stage != ""`), parallel running lanes (matching the focused agent's worktree first, then any running/failed lane), and sequential `m.checks` (plus `m.laneChecks` fallback).
- Added `verifyGateBlock` and check-row/tail formatters (`internal/tui/dashboard_render.go`), wired into `inspectorHeaderLines` so the Verification Gate block renders at the top of the Live Inspector whenever `m.stage == stageVerify` or any active check is `CheckRunning` or `CheckFailed`, showing status glyphs, elapsed/duration timings, log filenames, and up to `verifyTailMaxLines` (`6`) lines of failed check `Tail` output.
- Added unit tests in `internal/tui/tui_test.go` (`TestDashboardActiveChecksSequentialLaneAndFinalGate`, `TestLiveInspectorVerificationGateBlock`) covering sequential, lane, and final-gate `activeChecks()` precedence as well as Live Inspector rendering and clearing.

## Deviations

### Task 1

- Kept the activity divider title as `"Global Activity"` in `renderActivityLimit` (`internal/tui/dashboard_render.go`) because existing drawer/usage tests assert `"Global Activity"` and renaming it to `"Event Log"` belongs with the Master-Detail layout work.

### Task 2

- None.

## Open issues

### Task 1

- None.

### Task 2

- None.

## Next-phase notes

### Task 1

- `inspectorStream` now emits `toolBadge` labels (e.g. `READ  <arg>`) and `› <thought>` lines in chronological order; any upcoming render tests for the Live Inspector should match `READ`/`EDIT`/`BASH` badges rather than lowercase verbs.

### Task 2

- `inspectorHeaderLines` now includes `verifyGateBlock` above the stream and `inspectorViewport`/`compactInspectorViewport` automatically account for its row count when computing stream scroll bounds; Phase 2's Master-Detail layout and `[V] Verify Gate` card can reuse `activeChecks()`, `hasRunningOrFailedCheck`, and `verifyCheckGlyph`/`verifyCheckTiming` directly.

## Files touched

- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 3.1s, test 34.6s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
