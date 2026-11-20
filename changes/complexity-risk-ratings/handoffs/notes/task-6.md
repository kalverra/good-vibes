## Done

- Bumped `internal/feed.Version` to `9` and replaced `effort`/`effort_inherited`/`effort_reason` with `complexity`, `complexity_reason`, `risk`, and `risk_reason` on `Change` (levels only), `Phase`, and `Segment`.
- Updated the `internal/feed/testdata` fixtures (`designed-change` and `running-change`) and regenerated `internal/feed/testdata/document.golden.json` for schema v9.
- Updated `TestBuildEffort` to `TestBuildRatings` and updated `TestBuildSegments` in `internal/feed/feed_test.go`.
- Bumped `FEED_VERSION = 9` in `internal/herdr/mod/feed.js` and replaced `effortChip` in `internal/herdr/mod/panel.js` with `ratingChips` rendering `C:<badge>` and `R:<badge>` chips with `high` warning tone (`t.ansi3`) and hover reason tooltips.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 7 can now migrate `internal/cli/change_cmds.go`, `internal/watch`, and `internal/tui` to `runview.View.Ratings` and per-phase/per-segment `Complexity`/`Risk` fields.

## Commit

Bump feed to v9 and panel to complexity/risk chips

Expose complexity, risk, and per-axis reasons in the machine-readable status feed and Herdr panel so the UI reflects both orthogonal rating axes without design-level inheritance.
