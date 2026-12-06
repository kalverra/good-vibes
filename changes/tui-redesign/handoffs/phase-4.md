# Phase 4: Phase 4: Align landing screen and end-of-run report to the shared visual system

## Done

### Task 5: Restyle `readyView`, `signingView`, and `landedView` in `internal/tui/land.go` with the…

- `readyView`, `signingView`, and `landedView` now draw the shared `renderHeaderBar` with the change title on the left and the run ID on the right.
- The screens use aligned `Branch`, `Target`, and `Status` metadata rows and right-aligned `[ key ]` action rows.
- The footer is now plain `renderFooterHints` output with only movement and grouping hints, so action keys are not printed twice.
- `landModel` tracks terminal width through `tea.WindowSizeMsg`, caps content at 88 columns, and clips each status block and row to the width.
- `internal/tui/land_test.go` covers the header rule, metadata alignment, action keys, footer content, wide/narrow widths, and the signing/landed layouts.

### Task 6: Restyle `RenderRunReport` and `RenderNextSteps` in `internal/tui/report.go` to use the…

- `RenderRunReport` now draws the outcome and muted stats above a subtle `─` rule capped to the shared 88-column reading width, with the stop reason and recovery rows kept in the header.
- `reportStats` uses one quiet style instead of mixing default-fg values with muted units.
- The `spend by model` section has an aligned `MODEL`, `TOKENS`, `COST`, and `SHARE` header row; token and cost cells are right-aligned, model names are capped at 40 cells, and the share bar starts under its header.
- `RenderNextSteps` indents every step and pads its label so every command starts in the same column.
- `internal/tui/report_test.go` covers the rule width, muted plain-text output, model column alignment, and the padded next-step list. `internal/cli/land_test.go` accepts the padded `push:` label.

## Deviations

### Task 5

- The design named a `Status` metadata row but did not say what it holds. It summarizes commit count, grouping, and signature state on the ready and signing screens, and reads `merged` on the landed screen.
- The ready footer keeps `p grouping` only while the branch can replay. Movement and choose hints stay; every action key lives on its action row.

### Task 6

- The design named a `time` column in the `Models` table, but `orchestrate.ReportModel` carries only name, tokens, cost, and whether a cost exists. The fourth column is the existing share bar, labeled `SHARE`.
- `report.go` writes to an `io.Writer` and has no terminal width, so it uses the fixed `contentMaxWidth` rather than measuring the screen. Long model names truncate at 40 cells so the table stays inside that width.
- Issue text now caps at `contentMaxWidth - 6` instead of the old 96 cells, so issue rows stay inside the same reading width.

## Open issues

### Task 5

- Very narrow terminals (below roughly 32 columns) can overflow an action row by a few cells because the label has a four-cell floor. The screen is tested down to 60 columns.

### Task 6

- None for this task.

## Next-phase notes

### Task 5

- The end-of-run report can reuse the same shape: header bar, aligned metadata, then aligned tables. `fitBlock` is a `landModel` method; generalize it only if `report.go` needs the same clipping.

### Task 6

- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen from earlier phases; that docs pass remains open.
- `RenderNextSteps` callers that match exact spacing must expect the two-space indent and padded labels.

## Files touched

- `internal/cli/land_test.go`
- `internal/tui/land.go`
- `internal/tui/land_test.go`
- `internal/tui/report.go`
- `internal/tui/report_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: lint 2.2s, test 1m19.9s, test-runs 1m31.9s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
