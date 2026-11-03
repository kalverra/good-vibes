# Phase 2 handoff: Overview Mode layout and polished DAG cards

## Done

- `internal/tui/dashboard_render.go`
  - Added the Gate Consensus card as the terminal DAG node. It summarizes reviewer convergence with
    `○ waiting`, `⏳ n/m Reviewing`, `✓ n/m approved`, and `↺ changes requested`, plus approved, blocker, and nit
    counts.
  - The gate shares the agent-card grid. It uses the leftover column when readable and stacks under the agent row when
    `width / totalCards < 18`.
  - Rework rounds reverse the pipeline connectors to `◀──`, animate the packet right-to-left, and badge the worker
    status line with `(Round N: Fixing)`.
  - Agent cards now render a 5-bar throughput sparkline from `agentCard.throughput.render()`, right-aligned beside
    the status.
  - Reviewer cards render task verdict pills (`[✔]`, `[✗]`, live spinner, or blocked marker) with `N Block · M Nit`
    findings. Raw card prose (`doing`, `detail`, `lastVerdict`) was removed; prose now belongs to the inspector.
  - Added the Overview Mode bottom drawer: Global Activity on the left and Live Inspector on the right, separated by a
    rule and padded to equal height.
  - `renderInspector` resolves the focused agent through `focusIndex()`, shows `★ following` or `[PINNED]`, and shows
    the agent identity, verdict handling, wrapped tool calls, and wrapped thought prose.
  - Added `drawerLineLimit`, `joinPanes`, and `padPane` so both drawer panes share one vertical budget and width.
- `internal/tui/tui_test.go`
  - Added `TestDashboardOverviewSplitsActivityAndInspector`: verifies both pane labels share a row, the separator is
    present, global activity notes remain visible, and inspector tool/thought content streams.
  - Added `TestDashboardGateConsensusStates`: table coverage for waiting, reviewing, approved, and changes-requested
    gate states and their counts.
  - Added `TestDashboardCardsRenderSparklineAndVerdictPills`: verifies the rendered worker sparkline and approving /
    rejecting verdict pills.
  - Extended `TestDashboardPipelineShowsReviewerLoopback` with reversed connector and `(Round 2: Fixing)` assertions.
  - Updated existing assertions for the new pane label (`Global Activity`) and the narrower half-width activity pane.
- Verification: `go test -count=1 ./...` passes, `go test -race -count=1 ./internal/tui/` passes, `gofmt` is clean,
  and `golangci-lint run ./internal/tui/...` reports 0 issues.
- Docs: none required in this phase, per the design.

## Deviations

- The Gate Consensus card is part of the same card grid as the agents rather than a fixed-width third DAG stage. It
  shares the width calculation and stacks below the row when the grid would be unreadable. This keeps narrow terminals
  usable without shrinking every card below its content.
- Rework reverses all pipeline connectors, not only the reviewer-to-worker link, because the pipeline is rendered as
  a linear chip row rather than a graph edge. The direction is still unambiguous and matches the design's `◀──`
  requirement.
- The Overview Mode inspector is a condensed pane: identity, verdicts/findings, newest tools, and newest thoughts. The
  full-height, scrollable verdict/tool/thought breakdown is deferred to Phase 3, as the phase split intended.
- The card-level `★` auto-follow badge was not added in this phase. The Live Inspector header already shows
  `★ following` and `[PINNED]`; the card badge is left for the focus/keyboard phase.
- The activity pane keeps its existing truncation behavior, now inside a half-width pane. Full tool arguments and
  thought prose are available in the Live Inspector, which wraps instead of clipping.
- Tests that asserted full-width activity text were adjusted for the narrower pane; the underlying activity behavior
  did not change.

## Open issues

- Keyboard handling is still Phase 1 behavior: `1`-`9` attaches to an agent session instead of pinning the inspector
  and switching to Focus Mode. `v`, `f`, `esc`, and scrolling keys are not wired yet.
- `dashModel.view` is still not read by the renderer. Overview Mode is the only layout; Focus Mode is not implemented.
- `agentInspector.scrollOffset` is stored but not yet used by the inspector renderer or mutated by keys.
- The auto-follow `★` badge is not on the DAG cards. Add it from `focusIndex()`/`agentCard.lastEvent` when focus and
  pinning keys land.
- The whole dashboard does not yet degrade for terminal widths below 80 or heights below 20. The gate has a narrow
  stacking fallback, but the plan/cards/drawer layout still assumes a reasonable viewport. Phase 4 owns this.
- Activity lines can truncate at half width. If that becomes a problem, the activity pane needs wrapping or a
  narrower timestamp/role prefix.

## Files touched

- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `changes/tui-hybrid-views/handoffs/phase-2.md` (this file)

## Next-phase notes

- Wire Focus Mode through `dashModel.view`. `renderInspector` already produces the identity, verdict, tool, and
  thought content; it can be widened and given more height for the full-height inspector.
- Rework `Update` key handling before adding pinning: `1`-`9` currently attach to sessions. `a` should remain the
  attach key, while `1`-`9` set `focusedAgent`, turn off `autoFollow`, and enter Focus Mode from Overview.
- Use `focusIndex()`/`focusedInspector()` for the inspected slot in both modes. Add the `★` card badge from the same
  resolved index so it cannot drift from the inspector.
- Use `scrollOffset` when rendering the inspector stream and clamp it to the rendered line count. The tool and verdict
  buffers are already FIFO-bounded at 200 entries; thoughts are bounded to 16 KiB.
- `activityDivider`, `joinPanes`, and `padPane` are reusable for the Focus Mode 30/70 split.
- Global Activity remains `m.logs` through `pushNote`; no new log path is needed for Focus Mode.

## Run log

- Mode: balanced
- Checkpoints: task-6, task-7, task-8, task-9, task-10
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
