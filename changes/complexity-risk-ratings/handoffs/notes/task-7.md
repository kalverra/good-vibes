## Done

- Replaced the `EFFORT` column in `internal/cli/change_cmds.go` `status` table with `COMPLEXITY` and `RISK` columns backed by `view.Ratings`.
- Updated single-change `status <slug>` in `internal/cli/change_cmds.go` to print `complexity <level>, risk <level>` (omitting empty axes) via `formatRatings` and per-phase `[c:<badge> r:<badge>]` badges via `writeRatingRoster` and `viewRatings`, and removed the obsolete `writeSavedRoster` and `viewEfforts` helpers.
- Updated `internal/watch/render.go` to render `c:<badge> r:<badge>` badges (omitting empty axes) on the header, current phase line, and group lane rows via `phaseRatings` and `formatRatingBadges`.
- Replaced `TestStatusShowsEffort` with `TestStatusShowsRatings` in `internal/cli/implement_test.go` and `TestRenderEffortBadges` with `TestRenderRatingBadges` in `internal/watch/render_test.go`.

## Deviations

None.

## Open issues

- `internal/tui` still reads `runview.View.Effort` and `Phase.Effort` until Phase 4 updates the TUI start screen and dashboard.

## Next-phase notes

- Phase 4 can migrate `internal/tui` to `runview.View.Ratings` and `Phase.Complexity`/`Risk` (+ reasons), after which Phase 5 can remove the remaining `Effort` fields from `internal/runview`.

## Commit

Surface complexity and risk in status and watch

Replace single-axis effort badges in `good-vibes status` and `good-vibes watch` with independent complexity and risk badges. This aligns CLI status output and the watch TUI with the split rating model already exposed by `internal/runview`.
