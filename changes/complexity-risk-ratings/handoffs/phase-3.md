# Phase 3: Phase 3: Surface complexity and risk in runview, feed v9, watch, CLI status, and Herdr panel

## Done

### Task 5: Update `internal/runview` to expose `View.Ratings`, per-phase `Complexity`/`Risk` and reasons (without inheritance), and independent per-axis `Segment` sharing, with `runview` tests.

- Added `View.Ratings` (`change.Ratings`) populated via `change.EffectiveRatings(todo, meta)` in `internal/runview`.
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Phase` from each design phase with no inheritance (leaving lane-only phases unrated).
- Added `Complexity`, `ComplexityReason`, `Risk`, and `RiskReason` to `runview.Segment` with independent per-axis sharing via `sharedRating`.
- Updated the `parallel-change` fixture and added `runview` tests covering per-phase ratings, proposal fallback, lane-only phases, and independent per-axis segment sharing.

### Task 6: Bump `internal/feed` to `Version = 9` with `complexity`, `risk`, and reason fields (updating fixtures and golden JSON), and update `internal/herdr/mod/feed.js` (`FEED_VERSION = 9`) and `panel.js` (`ratingChips` with hover reasons) with feed and embedded-mod tests.

- Bumped `internal/feed.Version` to `9` and replaced `effort`/`effort_inherited`/`effort_reason` with `complexity`, `complexity_reason`, `risk`, and `risk_reason` on `Change` (levels only), `Phase`, and `Segment`.
- Updated the `internal/feed/testdata` fixtures (`designed-change` and `running-change`) and regenerated `internal/feed/testdata/document.golden.json` for schema v9.
- Updated `TestBuildEffort` to `TestBuildRatings` and updated `TestBuildSegments` in `internal/feed/feed_test.go`.
- Bumped `FEED_VERSION = 9` in `internal/herdr/mod/feed.js` and replaced `effortChip` in `internal/herdr/mod/panel.js` with `ratingChips` rendering `C:<badge>` and `R:<badge>` chips with `high` warning tone (`t.ansi3`) and hover reason tooltips.

### Task 7: Update `internal/cli/change_cmds.go` (`status` table, single-change view, and roster output) and `internal/watch/render.go` to display complexity and risk badges, with CLI and watch tests.

- Replaced the `EFFORT` column in `internal/cli/change_cmds.go` `status` table with `COMPLEXITY` and `RISK` columns backed by `view.Ratings`.
- Updated single-change `status <slug>` in `internal/cli/change_cmds.go` to print `complexity <level>, risk <level>` (omitting empty axes) via `formatRatings` and per-phase `[c:<badge> r:<badge>]` badges via `writeRatingRoster` and `viewRatings`, and removed the obsolete `writeSavedRoster` and `viewEfforts` helpers.
- Updated `internal/watch/render.go` to render `c:<badge> r:<badge>` badges (omitting empty axes) on the header, current phase line, and group lane rows via `phaseRatings` and `formatRatingBadges`.
- Replaced `TestStatusShowsEffort` with `TestStatusShowsRatings` in `internal/cli/implement_test.go` and `TestRenderEffortBadges` with `TestRenderRatingBadges` in `internal/watch/render_test.go`.

## Deviations

### Task 5

- Kept legacy `Effort`, `EffortInherited`, and `EffortReason` fields on `View`, `Phase`, and `Segment` alongside the new rating fields so `internal/feed`, `internal/watch`, `internal/cli`, and `internal/tui` continue compiling until their Phase 3 tasks and Phase 5 removal.

## Open issues

### Task 5

- `View.Effort`, `Phase.Effort*`, and `Segment.Effort*` remain in `internal/runview` for Phase 5 cleanup once all Phase 3 callers migrate to `Ratings` and per-axis fields.

### Task 7

- `internal/tui` still reads `runview.View.Effort` and `Phase.Effort` until Phase 4 updates the TUI start screen and dashboard.

## Next-phase notes

### Task 5

- Task 6 (`internal/feed`, `internal/herdr/mod`) and Task 7 (`internal/cli/change_cmds.go`, `internal/watch`, `internal/tui`) can now read `View.Ratings`, `Phase.Complexity`/`Risk` (+ reasons), and `Segment.Complexity`/`Risk` (+ reasons) directly from `internal/runview`.

### Task 6

- Task 7 can now migrate `internal/cli/change_cmds.go`, `internal/watch`, and `internal/tui` to `runview.View.Ratings` and per-phase/per-segment `Complexity`/`Risk` fields.

### Task 7

- Phase 4 can migrate `internal/tui` to `runview.View.Ratings` and `Phase.Complexity`/`Risk` (+ reasons), after which Phase 5 can remove the remaining `Effort` fields from `internal/runview`.

## Files touched

- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/changes/designed-change/design.md`
- `internal/feed/testdata/project/changes/designed-change/proposal.md`
- `internal/feed/testdata/project/changes/running-change/design.md`
- `internal/feed/testdata/project/changes/running-change/proposal.md`
- `internal/feed/testdata/project/good-vibes-worktrees/running-change/changes/running-change/design.md`
- `internal/feed/testdata/project/good-vibes-worktrees/running-change/changes/running-change/proposal.md`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/panel.js`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/design.md`
- `internal/runview/testdata/project/.good-vibes/worktrees/parallel-change/changes/parallel-change/proposal.md`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, task-7
- Verify: verify passed: lint reused, changed: internal/cli/change_cmds.go, test reused; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
