# Phase 1 handoff

## Done

- Added `internal/runview` with `Load`, `ChangeCopy`, `View`, `Phase`, `Task`, `Lane`, `Position`, `Review`, `Segment`,
  `Segments`, and `Next`.
- Ported the copy rule, lane-tick progress, the `panel.js` phase-state rule, segments, pending role, lane rows, and
  review parsing. All spend comes from `Run.Usage`.
- Added a checked-in parallel fixture at `internal/runview/testdata/project` and tests for the copy rule, lane ticks,
  phase state, segments, next task, lane-only phases, reviews, and wrong slugs.
- Moved `status` text and the implement preview onto the view. Deleted `changeForRun`, `laneTicks`, `doneTaskSet`,
  `moreDoneTasks`, and `doneTasks` from `internal/cli`.
- Updated the copy-rule paragraph in "Worktree and main tree" in `docs/concepts/orchestrated-runs.md`.

## Deviations

- The segment table test builds its 35-phase view directly instead of checking in a 35-phase design fixture. The rule
  under test is `Segments`; file loading is covered by the parallel fixture.
- The copy-rule cases use one fixture with edits per case instead of five separate project fixtures.
- `status` hides a done run once its worktree no longer holds more ticks. Without this, a landed run kept showing
  `(run)` and the land command, which the old `changeForRun` suppressed.

## Open issues

- `internal/tui/form.go` was already modified in the working tree when this phase ran, and its tests fail. The failures
  are unrelated to `run-view`; phase 2 dashboard work should rebase onto or wait for that edit.

## Files touched

- `internal/runview/runview.go`
- `internal/runview/review.go`
- `internal/runview/runview_test.go`
- `internal/runview/testdata/project/**`
- `internal/cli/change_cmds.go`
- `internal/cli/implement.go`
- `docs/concepts/orchestrated-runs.md`
- `changes/run-view/design.md`

## Next-phase notes

- `runview.Load` returns `Run == nil` for a change that never ran, and `Change == nil` only when no copy can be read.
- `View.InRun` is the copy-rule signal phase 2 should use when it needs the worktree path.
- Role lineups stay out of `runview`; the feed still builds them.
