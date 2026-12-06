# Task 3 handoff

## Done

- Added the on-demand Phase Customizer (`p`) with an aligned `#` / `PHASE` / `RISK` / `BUILD` / `REVIEW` table, muted `default` cells, accented `*` overrides, a divider and `Final gate` row, and a two-line selected-row context footer.
- Customizer keys edit the selected row directly: `↑/↓` select, `w` worker, `r` reviewer, `c` cadence, `x` reset to the run baseline, `s`/`enter` start, and `esc` returns to the Launchpad.
- The Launchpad footer now promises `p phases` whenever the table has rows; single-session runs still hide it.
- Restyled `roleEditor` as a `Select <target>` model picker with aligned `MODEL`, `PROVIDER`, `COST (in/out)`, `IQ`, and `SPEED` columns, plus the existing compact row below the table's readable width.
- Added tests for customizer open/close, overrides and reset, the final gate row, one-phase runs, picker target labels, aligned columns, and width bounds at 80/100/180 columns.

## Deviations

- The task named tests in `internal/tui/tui_test.go`, but two existing model-menu assertions in `internal/tui/model_display_test.go` expected the provider tag inside the model cell. They now assert the separate `PROVIDER` column; the behavior they protect is unchanged.
- The design says default cells match the run default. The table compares worker and reviewers with the run-wide values and cadence with the cadence most phases share, so editing one phase does not mark every row as an override. A non-planning one-phase run compares and resets against the selected preset instead.

## Open issues

- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen with an `All phases` row. They need a docs pass before this change closes.
- The `PickForPhase` boundary picker still uses the old card layout with provider, price, IQ, and speed. The design wants it folded onto the Launchpad row grammar; that was deferred from task 2.
- `m rounds` still has no `orchestrate.Draft` setter, so no rounds control appears in the Launchpad or customizer.
- The final gate's baseline is recomputed from a fresh `Draft` on each render. That keeps reset correct without new orchestration APIs, but a future gate-reset method would simplify it.

## Next-phase notes

- The dashboard can now use `renderHeaderBar`, `renderFooterHints`, `statusStyle`, `riskStyle`, and the quiet `readBadgeStyle`/`editBadgeStyle`/`bashBadgeStyle` helpers from task 1.
- Keep the customizer start-screen-only. The boundary picker has its own `focus`/`scope` path and should be migrated separately so its tests do not assert a view that no longer exists.
- If a docs task lands, update `implement-sessions.md` before the close-out rather than after the ADR.

## Commit

feat(tui): add phase customizer and model table

Keep the common run-wide setup on the Launchpad and move per-phase edits into an on-demand table, so half-screen terminals no longer carry a permanent second pane. The model picker now aligns provider, cost, IQ, and speed in one table so model choices are easier to scan.
