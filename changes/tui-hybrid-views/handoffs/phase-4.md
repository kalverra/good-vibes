# Phase 4 handoff: Viewport responsiveness and documentation

## Done

- `internal/tui/dashboard_render.go`
  - Added `compactViewport()` with the 80-column and 20-line thresholds. Unknown dimensions (zero) are not treated as
    narrow, so tests and callers that have not received a resize keep the split layouts.
  - `render()` now dispatches to `renderCompact` or `renderCompactFocus` when the terminal is too small.
  - `renderCompact` stacks Overview Mode in one column: header, a one-line plan summary, one line per agent plus the
    Gate Consensus row, then Global Activity stacked above the Live Inspector, then the footer.
  - `renderCompactFocus` stacks the Focus frame: collapsed summary, a one-line pipeline chip row, the full-width Live
    Inspector, then the footer. The sidebar minimap is replaced because a single column cannot hold it.
  - Added row budgets (`compactDrawerBudget`, `compactDrawerRows`, `compactFocusInspectorHeight`, `compactAgentLimit`
    behavior in `renderCompactAgents`). Very short terminals drop the plan, the agent list, or drawer panes instead of
    letting rows run past the viewport.
  - `renderActivity` and `renderInspector` now delegate to `renderActivityLimit` and `renderInspectorLimit`, so the
    compact drawer can request exact row counts while the normal Overview drawer keeps `drawerLineLimit`.
  - `inspectorViewport` and `clampedScrollOffset` understand the compact layout, so scrolling clamps to the rows the
    compact pane actually draws.
  - Lowered the `frameWidth` floor from 40 to 20 columns so terminals narrower than 40 render at their real width
    instead of being forced wider.
  - `renderFooter` now truncates each line to the frame width. The Focus footer's key hints previously overflowed
    narrow terminals.
- `internal/tui/tui_test.go`
  - Compact threshold coverage at exactly 80 columns / 20 lines and just below each.
  - Overview compact coverage: stable width bounds, one-line agent cards, collapsed plan, and Global Activity stacked
    above the Live Inspector rather than joined side by side.
  - Focus compact coverage: pipeline and inspector stack in separate rows, the inspector divider spans the full frame,
    and the scroll viewport reports the compact width.
  - Short-terminal coverage for both modes, plus a table-driven bounds test over width-only, height-only, combined, and
    very narrow sizes.
  - Compact inspector scrolling coverage: newest-line follow, `↑N` label, old-line reveal, clamp at the oldest line,
    and return to the tail.
- `docs/reference/commands.md`
  - Added a Dashboard keys table covering `v`, `1`-`9`, `f`, `esc`, `j`/`k` and arrows, `a`, and `q`/`ctrl+c`.
  - Documented the `[PINNED]` and `★ following` markers and the single-column fallback below 80 columns or 20 lines.
- `docs/llms.txt`
  - Regenerated with `good-vibes docs index`; the index content was already current, so the file did not change.

## Deviations

- The design describes the compact fallback as a single-column layout but does not say what each mode keeps. Focus
  compact drops the 30/70 minimap and renders a one-line pipeline chip row above the inspector instead. A sidebar
  minimap in a narrow single column would either clip or consume most of the inspector.
- The compact drawer uses deterministic row budgets rather than a fixed number of log lines. `compactDrawerRows`
  subtracts the header, plan, agent rows, and footer, so the same number drives rendering and scroll clamping.
- `frameWidth` no longer clamps every frame to 40 columns. The floor is now 20, which is what makes sub-40-column
  terminals render at their real width. Terminals below 20 columns still render 20 columns wide.
- Footer hint lines are truncated to the frame width. This was not in the design, but the new bounds test showed the
  Focus footer overflowing at 60 columns and below.
- The compact agent list can collapse trailing rows into `+N more`. On very short terminals this can hide the Gate
  Consensus row, which is expected degradation rather than a separate gate-only summary.
- Task 16 (compact layout) also landed the first compact tests because the render dispatch and its tests were easier to
  verify together. Task 17 then added the bounds table, the collapsed-plan assertions, and compact scrolling coverage.
- Task 18 refined the already-present keybindings table instead of adding it from scratch: it added the `q` alias,
  split the scroll directions, and documented `[PINNED]` / `★ following`.

## Open issues

- Terminals smaller than the header plus footer (roughly under five rows) have no final hard clamp; the frame can still
  exceed the viewport height. Normal narrow and short terminals down to 12 rows are covered by tests.
- Terminals narrower than 20 columns render at 20 columns, so the last few columns can still clip below that width.
- The compact agent list may hide the Gate Consensus row when the height budget is tight; the gate is still visible in
  Focus Mode's pipeline line, but Overview compact has no separate gate summary in that case.
- Compact Overview intentionally collapses the task list to one line, so individual task rows are not visible until the
  terminal grows past the compact thresholds.
- Thought prose still has no full markdown renderer. Backticked spans get the inline code style, but headings, lists,
  and fences are shown as wrapped plain text. This predates this phase.
- `good-vibes check` still reports the pre-existing stale warning for `docs/guides/markdown.md`. This change does not
  touch that doc.
- The design's Approach and Risks sections still describe the shipped behavior: dynamic pane widths, a compact
  fallback below the thresholds, `fit`/`ansi.Truncate` width safety, and FIFO inspector buffers. No design edits were
  needed.

## Files touched

- `internal/tui/dashboard_render.go`
- `internal/tui/tui_test.go`
- `docs/reference/commands.md`
- `docs/llms.txt` (regenerated, content unchanged)
- `changes/tui-hybrid-views/handoffs/phase-4.md` (this file)

## Next-phase notes

- This is the last phase in the design. The change is ready for close-out; write `changes/tui-hybrid-views/closeout.md`
  with the close skill before a person runs `good-vibes done`.
- Verification run for this phase:
  - `go test -count=1 ./...`
  - `go test -race -count=1 ./internal/tui/`
  - `golangci-lint run ./internal/tui/...`
  - `good-vibes docs lint`
  - `good-vibes docs index`
  All pass.
- If a later change touches the compact layout, keep `compactViewport`, `compactDrawerRows`, and
  `compactInspectorViewport` in sync. The renderer and the scroll clamp must agree on the drawer row count.
- If a later change adds dashboard keys, update the `### Dashboard keys` table in `docs/reference/commands.md` and run
  `good-vibes docs index` plus `good-vibes docs lint`.

## Run log

- Mode: balanced
- Checkpoints: task-16, task-17, task-18, task-19
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
