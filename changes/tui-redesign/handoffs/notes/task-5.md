# Task 5: Restyle the landing screen

## Done

- `readyView`, `signingView`, and `landedView` now draw the shared `renderHeaderBar` with the change title on the left and the run ID on the right.
- The screens use aligned `Branch`, `Target`, and `Status` metadata rows and right-aligned `[ key ]` action rows.
- The footer is now plain `renderFooterHints` output with only movement and grouping hints, so action keys are not printed twice.
- `landModel` tracks terminal width through `tea.WindowSizeMsg`, caps content at 88 columns, and clips each status block and row to the width.
- `internal/tui/land_test.go` covers the header rule, metadata alignment, action keys, footer content, wide/narrow widths, and the signing/landed layouts.

## Deviations

- The design named a `Status` metadata row but did not say what it holds. It summarizes commit count, grouping, and signature state on the ready and signing screens, and reads `merged` on the landed screen.
- The ready footer keeps `p grouping` only while the branch can replay. Movement and choose hints stay; every action key lives on its action row.

## Open issues

- Very narrow terminals (below roughly 32 columns) can overflow an action row by a few cells because the label has a four-cell floor. The screen is tested down to 60 columns.

## Next-phase notes

- The end-of-run report can reuse the same shape: header bar, aligned metadata, then aligned tables. `fitBlock` is a `landModel` method; generalize it only if `report.go` needs the same clipping.

## Commit

feat(tui): restyle landing screen

The landing, signing, and landed screens now share the header bar, capped width, and plain footer used by the rest of the TUI. Action keys sit on right-aligned rows, so the footer no longer repeats them.
