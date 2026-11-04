# Handoff: Phase 2 — Redesign the Herdr panel UI

## Done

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

## Deviations

- The design names `runButtons` only indirectly. The old function bundled Run, Resume, Design, Handoff, and Review in
  one bottom row. It was replaced with the focused exports above, and the old `runButtons` export was removed because
  nothing else imported it.
- The design says the stop banner places **Resume** via `resumeButton(change, run)`. That helper only produces a button
  for a stopped or failed run, so a live blocked run shows the banner and **Peek** without Resume until the binary saves
  the stop. This matches the existing resume rules.
- The queued-lane rule was implemented as written (no live terminal, zero tasks done, round at most 1, not blocked),
  with an added `not completed` guard so a finished zero-task lane cannot fold into the queued footer.
- Added `this.expandedQueuedLanes` alongside the design's `expandedDonePhases` and `expandedQueuedPhases` so the
  queued-phase footer can expand independently of the plan checklist.
- The docs task also required refreshing `docs/llms.txt`, because the panel guide's summary line changed and
  `good-vibes check` warned that the generated index was stale.

## Open issues

- There are no JavaScript unit tests for the mod. Validation is `herdr-app check` through
  `go test ./internal/herdr/`, and its own help notes that it does not check layout, paint, deferred slots, nested views,
  later interactions, or asynchronous states. A person should still open the installed panel against a real parallel
  run to check narrow widths, lane wrapping, and banner behavior.
- `lane.verify` is exposed in the feed but the lane card shows only the run-level verify pill in the HUD. Per-lane
  verify remains available if a later change wants it.
- A lane that is saved as `running` but has no live terminal, zero tasks done, and round at most 1 satisfies the
  design's queued-lane rule and will be folded into the queued footer. This is rare because the binary normally marks a
  blocked or interrupted lane as stopped with a pending role.
- The plan card always renders, even for a proposed change with no design, where it shows `No phases in the design yet.`
  This is intentional but differs from the old card's "This change has not started yet." message.

## Files touched

- `internal/herdr/mod/panel.js`
- `internal/herdr/mod/actions.js`
- `internal/herdr/mod/spaces.js`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/llms.txt`

## Next-phase notes

- This was the last implementation phase. Close-out should call out that the panel's visual behavior is validated only
  by `herdr-app check` plus manual inspection, not by automated UI tests.
- The feed contract for the panel is now `run.lanes` plus the existing `change.phases`, `run.roles`, and `run.review`
  fields. Keep any later panel work keyed by `lane.team` / `role.team` (`p<phase>`).
- `run.pending` uses the qualified `role-p<phase>` form for parallel lanes; `lane.pending` remains the base role.

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: passed
- Rounds used: 1 of 2
