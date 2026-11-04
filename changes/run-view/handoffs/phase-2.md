# Phase 2 handoff

## Done

- Rebuilt feed `buildChange` and `buildRun` on one `runview.Load` per change.
- Added `Phase.State` and `Change.Segments`, included lane-only phases, and bumped `feed.Version` and `FEED_VERSION` to
  3.
- Removed the feed's `watch` import and the copied `displayChange`, `countTodo`, `laneTicks`, `doneTaskSet`,
  `moreDoneTasks`, `doneTasks`, `pendingRole`, and `reviewFromWatch` helpers.
- Regenerated `internal/feed/testdata/document.golden.json` and added a segment/state test for the parallel fixture.
- Made `panel.js` walk `change.segments`, read `phase.state`, and draw segment summaries from the wire block. Deleted
  `phaseState`, `groupUsage`, the grouping loop, and the lane-only branch of `phaseEntries`.
- Made the progress bar read `phase.state`.
- Updated `docs/reference/commands.md`, `docs/guides/herdr.md`, and the `sources` of
  `docs/concepts/orchestrated-runs.md`.

## Deviations

- Added `Attempt`, `VerifyFails`, and `MaxVerifyFails` to `runview.Lane` and updated the design. The panel's lane round
  label needs those wire fields, and the design's Lane struct omitted them.
- A corrupt run record makes `runview.Load` fail, so the feed reports the error and shows the change without progress.
  The old feed still counted the design's ticks. No fixture covers this, and the design says a run that cannot be read
  fails the load.

## Open issues

- The panel was checked with `herdr-app check`, not by hand in the app. The manual check in Verification still needs a
  live parallel run.
- `internal/tui/form.go` still has unrelated uncommitted edits and failing tests, so `go test ./...` is red outside this
  change.

## Files touched

- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod/feed.js`
- `internal/cli/cli_test.go` (feed version assertion)
- `internal/runview/runview.go` (lane attempt and verify fields)
- `changes/run-view/design.md`
- `docs/reference/commands.md`
- `docs/guides/herdr.md`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- `runview.View` now carries segment and phase state; `watch.Render` should take the view and a tail, and must not
  recompute progress.
- `watch.LoadTail` keeps the top-level newest-file rule from `watch.loadLog`.
