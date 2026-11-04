---
slug: herdr-panel-redesign
run: 20261103-221827-herdr-panel-redesign
outcome: done
generated: 2026-11-04T00:19:45Z
---

# Run summary: herdr-panel-redesign

## Outcome

- Status: done
- Branch: herdr-panel-redesign
- Final verdict: no final review

## Totals

- Tasks: 3 of 3
- Phases: 2
- Checkpoints: 3
- Duration: 6m40s
- Cost: $—
- Input tokens: 0
- Output tokens: 0
- Cache read tokens: 0

## Phases

### Phase 1: Per-lane status in the feed

Tasks:

- [x] Add `Lane` and `Run.Lanes` to `internal/feed/feed.go`, populate per-lane progress, verify, pending, landed, and worktree fields from `orchestrate.Run` and `watch.Snapshot`, qualify parallel `Run.Pending` with `-p<phase>`, and update `internal/feed/feed_test.go` and `internal/feed/testdata/document.golden.json`.

Phase totals: 1 checkpoints, 1m48s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Redesign the Herdr panel UI

Tasks:

- [x] Update `internal/herdr/mod/panel.js`, `internal/herdr/mod/actions.js`, and `internal/herdr/mod/spaces.js` to render the segmented phase progress bar on change rows, the collapsible phase checklist with header document buttons on the selected change, the top stopped/blocked alert banner with inline Peek and Resume actions, the compact HUD and clickable review pill, and the parallel phase lane cards with shortened model names, inline lane worktree buttons, and collapsed queued phases.
- [x] Docs: update `docs/guides/herdr.md` and `docs/reference/commands.md` to describe the `lanes` feed array and the redesigned panel layout, then run `good-vibes docs lint`.

Phase totals: 2 checkpoints, 4m52s, $—, 0 input / 0 output / 0 cache tokens

Checkpoints: task-2, task-3 Review fixes: 0 Integration checks: 0

#### Done

- Reworked the changes list in `internal/herdr/mod/panel.js`:
  - Each row now shows a lifecycle pill and, when a run exists, a status dot and word beside the slug.
  - The flat progress bar is replaced by one segment per design phase, weighted by that phase's task count and colored
    done, active, or untouched. The old bar remains the fallback when a change has no phases.
- Added the selected change's plan card:
  - Title, slug, lifecycle pill, and header actions: **Design**, **Handoff**, and the primary **Run** button for a
    designed change that has never run.
  - Collapsible phase checklist. Consecutive completed phases fold into one summary row, the untouched tail folds into
    one summary row, and current or partially done phases stay expanded.
- Reworked the run card:
  - Top stop banner for stopped or failed runs and for live agents reporting `blocked`. It cleans nested role prefixes
    and transcript paths from the stop reason, highlights the matching role, and places **Peek** and **Resume** inline.
  - Compact HUD with elapsed time, spend, branch, the main worktree button, and pills for round (sequential only),
    verify, and the review verdict. The review pill opens the verdict in the document viewer.
  - Parallel runs render phase lane cards: status dot, `Phase N: Name`, task progress, round, inline lane worktree
    button, task text for blocked and active lanes, and clickable agent pills with inline pin controls.
  - Blocked lanes sort first, then active lanes, then completed lanes. Unstarted lanes collapse into one expandable
    queued-phases footer.
  - The shared worker and reviewer lineup appears once with provider prefixes stripped. Agent pills repeat a model only
    when a lane overrides the first lane's lineup.
  - Sequential runs still show the current phase and task above compact agent rows with shortened model names.
- Split the action exports in `internal/herdr/mod/actions.js` into `runButton`, `resumeButton`,
  `changeDocumentButtons`, and `reviewDocument` so each control sits where the design places it.
- Changed `internal/herdr/mod/spaces.js` so the main worktree button and each lane's worktree button are separate
  controls. Lane buttons use the feed's `lane.worktree` and disappear once the lane has landed.
- Updated `docs/guides/herdr.md` and `docs/reference/commands.md` for the new panel layout and the `lanes` feed array,
  then regenerated `docs/llms.txt`.

## Final gate

- Rounds used: 0
- Final verify: passed
- Open blockers: none

## Open nits

None.
