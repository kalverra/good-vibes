# Phase 3 handoff: Focus Mode layout and keyboard navigation

## Done

- `internal/tui/dashboard_render.go`
  - `render()` now dispatches to `renderFocus` when `dashModel.view` is `viewFocus`; Overview Mode keeps the existing
    plan, DAG cards, and split drawer.
  - Focus Mode opens with `renderFocusSummary`: one run line with the change, phase, task, round, and run stats, then a
    rule. The full task list is not drawn.
  - `focusPaneWidths` splits the body into the minimap and inspector, and `focusBodyHeight` fills the rows between the
    summary and footer.
  - The vertical Pipeline Minimap shows worker → verify → reviewers → gate → approved with vertical connectors. Rework
    rounds flip the connectors to `▲`, and a compact lineup lists each agent with `★` on the focused one.
  - `renderFocusInspector` renders the full-height Live Inspector: identity, findings, the last five verdicts, then a
    scrollable stream of wrapped tool calls and thought prose. Both Focus Mode panes pad themselves to full height via
    `padFocusPane`.
  - Inspector scrolling uses `inspectorWindow` with `scrollOffset` counted back from the newest line. Overview and Focus
    share the same window. `inspectorScrollLabel` shows `↑N`, and `clampedScrollOffset` keeps the label honest after a
    resize or stream eviction.
  - The focused agent's DAG card carries a `★` in its top border.
- `internal/tui/dashboard.go`
  - Extracted dashboard key handling into `handleKey`.
  - `v` toggles the layout; `1`-`9` pin an agent, disable auto-follow, reset that stream, and open Focus Mode; `f`
    resumes auto-follow; `esc` returns to Overview Mode and resumes auto-follow; `j`/`down` and `k`/`up` scroll the
    inspector; `a` still attaches.
  - `resumeFollow` re-enables auto-follow and returns the newly focused stream to the live tail.
- `internal/tui/tui_test.go`
  - Focus rendering tests cover the collapsed summary, vertical minimap, inspector content, 30/70 split, and
    full-height panes.
  - Keyboard tests cover `v`, `1`-`9`, `f`, and `esc`, including `[PINNED]`, the `★` card badge, and auto-follow flags.
  - Added verdict-breakdown coverage and inspector scrolling coverage for `j`/`k` and the arrow keys, including scroll
    labels, clamping at both ends, and `f`/`esc` returning to the live tail.
- `docs/concepts/orchestrated-runs.md`
  - Documented Overview and Focus Mode, the 30/70 Focus split, auto-follow and pinning, the Live Inspector contents,
    and the new keys.

## Deviations

- Focus pane widths are clamped to a 16-column minimum each rather than a strict 30/70 split at every terminal size.
  The ratio holds at normal widths; the clamps keep both panes readable until Phase 4 adds the compact fallback.
- Scrolling is wired in both layouts, not only Focus Mode, because both draw the same inspector buffer. Focus Mode has
  the deep, full-height view; Overview gets the same scroll behavior in its smaller pane.
- `f` and `esc` also reset the newly focused agent's scroll offset to zero. The design only requires clearing
  `[PINNED]`; returning to the live tail is what resuming auto-follow should mean in practice.
- The inspector keeps tools and thoughts in separate buffers, so its stream renders tool history followed by thought
  prose rather than a true chronological interleave. The buffer model predates this phase, and prose still appears at
  the newest end.
- The verdict breakdown is capped to the last five verdicts so the pinned header does not crowd the stream out of a
  short pane.
- The minimap is a vertical stack of pipeline stage chips plus a compact lineup list, not a scaled-down copy of the
  horizontal DAG.

## Open issues

- Narrow-viewport degradation is still Phase 4 work. Widths below 80 columns and heights below 20 rows have no compact
  single-column fallback yet. Focus Mode clamps widths and pads height, but its summary/footer and the Overview
  plan/cards/drawer still assume a reasonable viewport.
- `1`-`9` no longer attach to a numbered agent; `a` is the only attach key. This is intended, but
  `docs/reference/commands.md` still needs its keybindings table updated in Phase 4.
- Thought prose has no full markdown renderer. Backticked spans get the inline code style, but headings, lists, and
  fences are shown as wrapped plain text.
- Scroll offsets are stored per agent. Re-pinning resets an agent's offset; switching away without re-pinning keeps
  the old position.
- `good-vibes check` reports a pre-existing stale warning for `docs/guides/markdown.md`. This change does not touch that
  doc.

## Files touched

- `internal/tui/dashboard_render.go`
- `internal/tui/dashboard.go`
- `internal/tui/tui_test.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/tui-hybrid-views/handoffs/phase-3.md` (this file)

## Next-phase notes

- Phase 4 owns the compact fallback for widths below 80 and heights below 20. A good seam is the top of `render()`
  plus `focusPaneWidths`: return a single-column layout and skip the split joins when the viewport is too small.
- Keep `focusBodyHeight` and `padFocusPane` in mind when adding the compact layout, because both Focus panes currently
  assume the split.
- Update `docs/reference/commands.md` with `v`, `1`-`9`, `f`, `esc`, `j`/`k`, and the `a` attach semantics.
- After the docs change, run `good-vibes docs index` and `good-vibes docs lint`.
- Phase verification: `go test -count=1 ./...`, `go test -race -count=1 ./internal/tui/`,
  `golangci-lint run ./internal/tui/...`, and `good-vibes docs lint` all pass.

## Run log

- Mode: balanced
- Checkpoints: task-11, task-12, task-13, task-14, task-15
- Verify: passed
- Rounds used: 1 of 3

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
