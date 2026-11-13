## Done

- Filtered `EventLog` in `dashModel.apply` (`internal/tui/dashboard_events.go`) so `m.pushNote` only records runner diagnostics (`event.AgentRole.IsZero()`) and agent errors (`harness.NoteError`), keeping `m.logs` focused on lifecycle transitions, runner notes, and errors.
- Replaced `agentInspector`'s split `tools` and `thoughts` fields (`internal/tui/dashboard.go`) with a single chronological `entries` ring buffer (`inspectorEntryLimit = 300`) supporting `entryTool`, `entryThought`, and `entryError`.
- Added `cleanThoughtFragment` and `addThought` coalescing (up to `inspectorThoughtWrapCap = 240` runes unless sentence/line punctuation or a non-thought entry intervenes) to drop punctuation/bullet-only streaming tokens and merge fragmented `NoteText` tokens.
- Updated `inspectorStream` (`internal/tui/dashboard_render.go`) to render `entries` in chronological arrival order using `toolBadge` for tool actions, `failStyle` for errors, and `italicStyle` with `› ` prefixes for thoughts.
- Updated affected `internal/tui/tui_test.go` assertions and added unit tests (`TestDashboardLogsFilterAgentNoise`, `TestAgentInspectorChronologicalInterleaving`, `TestAgentInspectorCleansAndCoalescesFragments`).

## Deviations

- Kept the activity divider title as `"Global Activity"` in `renderActivityLimit` (`internal/tui/dashboard_render.go`) because existing drawer/usage tests assert `"Global Activity"` and renaming it to `"Event Log"` belongs with the Master-Detail layout work.

## Open issues

- None.

## Next-phase notes

- `inspectorStream` now emits `toolBadge` labels (e.g. `READ  <arg>`) and `› <thought>` lines in chronological order; any upcoming render tests for the Live Inspector should match `READ`/`EDIT`/`BASH` badges rather than lowercase verbs.
