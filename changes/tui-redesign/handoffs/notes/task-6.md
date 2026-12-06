# Task 6: Restyle the end-of-run report

## Done

- `RenderRunReport` now draws the outcome and muted stats above a subtle `─` rule capped to the shared 88-column reading width, with the stop reason and recovery rows kept in the header.
- `reportStats` uses one quiet style instead of mixing default-fg values with muted units.
- The `spend by model` section has an aligned `MODEL`, `TOKENS`, `COST`, and `SHARE` header row; token and cost cells are right-aligned, model names are capped at 40 cells, and the share bar starts under its header.
- `RenderNextSteps` indents every step and pads its label so every command starts in the same column.
- `internal/tui/report_test.go` covers the rule width, muted plain-text output, model column alignment, and the padded next-step list. `internal/cli/land_test.go` accepts the padded `push:` label.

## Deviations

- The design named a `time` column in the `Models` table, but `orchestrate.ReportModel` carries only name, tokens, cost, and whether a cost exists. The fourth column is the existing share bar, labeled `SHARE`.
- `report.go` writes to an `io.Writer` and has no terminal width, so it uses the fixed `contentMaxWidth` rather than measuring the screen. Long model names truncate at 40 cells so the table stays inside that width.
- Issue text now caps at `contentMaxWidth - 6` instead of the old 96 cells, so issue rows stay inside the same reading width.

## Open issues

- None for this task.

## Next-phase notes

- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen from earlier phases; that docs pass remains open.
- `RenderNextSteps` callers that match exact spacing must expect the two-space indent and padded labels.

## Commit

feat(tui): restyle the end-of-run report

The report now shares the calm palette and reading width of the other screens, and its model and next-step tables line up so scan-heavy output stays easy to read.
