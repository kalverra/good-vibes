# Phase 1 handoff: state structures, inspector buffering, and sparklines

## Done

- `internal/tui/dashboard.go`
  - Added the `viewMode` enum (`viewOverview`, `viewFocus`) and `dashModel` fields `view`, `focusedAgent`,
    `autoFollow` (default true), and `inspectors map[int]*agentInspector`.
  - Added `agentInspector` with tool entries, thought prose, last-thought time, verdicts, and a scroll offset.
    Tools and verdicts evict oldest-first at `inspectorLogLimit` (200). Thoughts keep the newest 16 KiB on whole-line
    boundaries.
  - Added `inspector(index)` (creates on first use), `focusedInspector()`, `focusIndex()`, and `mostRecentWorking()`.
    Auto-follow picks the working agent with the newest `lastEvent`; a pinned focus keeps its slot; otherwise it falls
    back to `followAgent()` (blocked, then working, then worker).
  - `agentCard` gained `lastEvent` and `throughput`. `setRoles` now carries both across phase boundaries and preserves
    inspector buffers for slots whose role is unchanged.
- `internal/tui/sparkline.go`
  - `throughputTracker` keeps a rolling window of cumulative output-token samples (at most 6, yielding 5 rates) and
    resets on a backwards counter or timestamp.
  - `throughputRates` converts cumulative counts to per-second deltas; `sparkline` renders 5 bars from `▁▂▄▆█` scaled to
    the window peak, padding short windows on the left so card width stays fixed.
- `internal/tui/dashboard_events.go`
  - `EventLog` notes with `NoteAction`/`NoteError` append tool history (errors flagged `failed`); `NoteText` appends
    thought prose. `EventReviewDone` appends a `taskVerdict`. Usage events feed the throughput tracker.
  - `touchAgentEvent` stamps `lastEvent` for every agent-scoped event (plus usage and session events), which drives
    auto-follow.
- `internal/tui/tui_test.go`
  - Tests cover tool/thought/verdict recording through real events, 200-entry FIFO bounds for tools and verdicts, the
    16 KiB thought budget, auto-follow selection and every fallback, sparkline levels, and throughput rate/reset math.
- Verification: `go test -count=1 ./...` passes, `go test -race ./internal/tui/` passes, `gofmt` is clean, and
  `golangci-lint run ./internal/tui/...` reports 0 issues.
- Docs: none, per the task. No user-visible behavior changed in this phase.

## Deviations

- No design deviations. The approach and risks still match the code.
- The design sketched only the `agentInspector` fields. The phase added the supporting `inspectorToolEntry`,
  `taskVerdict`, `throughputSample`, and `throughputTracker` types and the 200-entry / 16 KiB limits named in the risks.
- `recordInspectorLog` treats `NoteError` as a failed tool call (first word as verb) so errors stay in chronological
  tool history. The design did not specify where error notes go.
- `setRoles` preserves inspector buffers only for slots whose role is unchanged; a new lineup starts with empty
  inspector streams. The design did not say whether stream history should survive a lineup change.

## Open issues

- The current `Update` handler still binds `1`-`9` to agent session attach. Phase 3's pinning keys collide with that
  binding and must replace or rework it before `[PINNED]` can work as designed.
- `view`, `focusedAgent`, `autoFollow`, `focusIndex`, `focusedInspector`, and `throughput.render()` are all wired and
  tested but not yet read by the renderer. Nothing references them outside the model and tests, so the dashboard still
  looks exactly as it did.
- `scrollOffset` lives on each `agentInspector` rather than on `dashModel`. Phase 3's scroll keys should mutate
  `focusedInspector().scrollOffset` and clamp it to the rendered stream length.
- `addThought` evicts to the newest whole line, so post-eviction prose can start mid-sentence even though it starts on
  a line boundary. Renderers should not assume the buffer begins with a complete thought.
- `focusedInspector()` returns a throwaway empty buffer when there are no agents. It does not store that buffer, so
  writing to it has no lasting effect.

## Files touched

- `internal/tui/dashboard.go`
- `internal/tui/dashboard_events.go`
- `internal/tui/sparkline.go`
- `internal/tui/tui_test.go`
- `changes/tui-hybrid-views/handoffs/phase-1.md` (this file)

## Next-phase notes

- Phase 2 should render cards from `agentCard.throughput.render()` (always exactly 5 characters) and use
  `agentCard.lastEvent` to place the `★` auto-follow badge. Do not recompute rates in the renderer.
- Resolve the inspected agent through `focusIndex()` / `focusedInspector()` in both modes. The inspector header needs
  `autoFollow` to choose between `[PINNED]` and the follow badge.
- The inspector stream is already FIFO-bounded, so the renderer can slice freely without re-checking limits.
- The throughput window is seeded when an agent starts working and extended on each usage event. Finished agents keep
  their last window, so cards can still show a sparkline after a turn ends.
- Global activity still uses `m.logs` and the existing `pushNote` path; Phase 2's split drawer can read it as-is.

## Run log

- Mode: balanced
- Checkpoints: task-1, task-2, task-3, task-4, task-5
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
