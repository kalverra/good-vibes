# Phase 2 handoff

## Done

- Added the `formFocus` state machine with `focusPhases`, `focusAgents`, and `focusHeader`.
- `tab` and `shift+tab` cycle the available panes. The phases pane is skipped when the form has no phase plan or final
  gate; the header is skipped in the standalone per-phase picker.
- The focused pane gets the cyan `focusStyle` border and the others keep `idleStyle`.
- Routed keys by focus: `↑/↓` select phases or agents, `enter` in the phases pane moves to agents, and `esc` in the
  agents pane returns to the phases pane (or the header when there is no master pane).
- Scoped `a`, `d`, `A`, `+/-`, and `←/→` to the pane that owns them. `s` and `q/ctrl+c` stay global.
- Cursor differentiation: the focused pane shows `▸`; the master phase row keeps a dimmed `│` while the agents pane is
  active. Only one pane shows a cursor at a time.
- Added focus cycle, enter/esc, cursor differentiation, accent border, and input-scoping tests.

## Deviations

- Existing tests used `tab` to move between phase rows. They now use `↑/↓`, matching the design.
- The style and team keys now work only in the header; tests that pressed them directly first move focus there.
- `esc` in a form with no master pane moves to the header before canceling, giving every focusable pane a consistent
  back behavior.

## Open issues

- Phase 3 still needs to replace the one-line phase rows and agent rows with the two-line formats.

## Files touched

- `internal/tui/form.go`
- `internal/tui/tui_test.go`

## Next-phase notes

- Use `selectionMarker` and `selectionStyle` for the master rows so the cursor rule stays in one place.
