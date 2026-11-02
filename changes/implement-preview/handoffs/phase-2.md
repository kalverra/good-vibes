# Phase 2 handoff

## Done

- Added `StyleChoice`, `StyleSingle`, and `Selection` in `internal/tui`.
- Taught the picker to render a plan block and a run-style row when those options are present.
- Left/right changes the style and reloads that style's lineup; a single session hides reviewers and the add row.
- `Pick` now returns a `Selection`; `PickForPhase` converts it back to roles, so the dashboard's per-phase picker is
  unchanged.
- Covered the start screen in `internal/tui/tui_test.go`.

## Deviations

- A visual check on an 80-column terminal showed the first hint line clipped. The start screen now joins its hints
  compactly and shows tasks as `[ ]`/`[x]` boxes, which also matches the design's "checkbox" wording.
- Added `styleLabel` so the summary line says `single session` instead of the internal name `single`.
- A phase with more than twelve tasks shows a window around the next task with earlier/more notes, so the lineup can
  never be pushed off screen. The design's "all tasks stay visible" was too optimistic.

## Open issues

The style list is resolved by the caller. This phase only renders it and returns the choice; Phase 3 builds the actual
mode choices from config.

## Files touched

- `internal/tui/preview.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Next-phase notes

Pass `Brief`, `Styles`, `Style`, and `Initial` in `tui.PickOptions`. `Pick` now returns `*Selection`; the old starting
picker call site had to use `.Roles`.
