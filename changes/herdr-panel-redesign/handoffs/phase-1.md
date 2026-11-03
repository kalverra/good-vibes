# Handoff: Phase 1 — Per-lane status in the feed

## Done

- Added `feed.Lane` and `Run.Lanes` (`json:"lanes"`) to `internal/feed/feed.go`, keeping `feed.Version` at 1.
  A run outside a parallel group emits `"lanes": []`, never `null`.
- Added `buildLanes`, which joins `run.Group.Lanes`, `watch.Snapshot.Lanes`, and the design's per-phase counts:
  - `team` is `p<phase>`; `phase_name` comes from the design.
  - `tasks_done` and `tasks_total` come from the matching `feed.Phase`.
  - `task_text`, `round`, and `max_rounds` come from the run and snapshot.
  - `verify` and `pending` come from the lane's saved cursor.
  - `landed` is `i < run.Group.Landed`; a landed lane reports an empty `worktree`.
- `pendingRole` now qualifies a base lane role with `-p<phase>` and leaves an already-qualified role unchanged.
- `buildRun` now receives the change's phases so `Run.Lanes` can carry per-phase task progress.
- Updated `internal/feed/feed_test.go`:
  - `TestBuildOneChangeAndBadSlug` asserts both `running-change` lanes: phase name, task counts, task text, round,
    status, worktree, and landed flag.
  - `TestBuildLanesLandedAndPending` covers a landed lane clearing its worktree and both pending-qualification branches.
- Regenerated `internal/feed/testdata/document.golden.json`; all runs now carry `lanes` (empty for sequential runs,
  two entries for `running-change`).

## Deviations

- The design's verification says to check pending roles on the `running-change` fixture, but that fixture has no lane
  `pending` value. Rather than change the shared fixture, `TestBuildLanesLandedAndPending` loads the fixture run, sets a
  lane pending value and `group.landed = 1`, saves it, and then builds the feed. This exercises the same code path
  without disturbing the golden output.
- The fixture's lane-level `verify` is empty even though run-level `verify` is `passed`. That is expected: the design
  sources `Lane.Verify` from the lane's saved cursor, not the run. The tests assert the empty value instead of copying
  the run-level result.
- No docs changes were needed in this phase; the docs task belongs to Phase 2.

## Open issues

- `lane.verify` can be empty while `run.verify` is set. The panel must render each lane's own value and not assume it
  mirrors the run.
- `run.pending` for a parallel lane is now `role-p<phase>` (for example `reviewer-1-p5`). The panel's role matching must
  accept that form, while `lane.pending` stays the unqualified base role.
- Landed lanes have `worktree: ""`. The panel must not render a lane worktree button when `landed` is true or the
  worktree is empty.
- Lane `status` uses the orchestrator's values: `pending`, `running`, `done`, or `stopped`.

## Files touched

- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`

## Next-phase notes

- `run.lanes` is available for both single-phase and parallel runs, but is always empty outside a parallel group, so
  `run.lanes.length > 0` is the branch between lane cards and the sequential team list.
- `change.phases` already carries the per-phase task counts the segmented bar and plan checklist need; no new feed field
  is required for Phase 2.
- Keep the panel's lane lookup keyed by `team` (`p<phase>`) or `phase`, matching the existing `roles[].team` marker.

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: failed: 
- Rounds used: 1 of 2
