# Handoff: Phase 1 — Per-role and in-flight usage tracking in orchestrate

## Done

- Added `UsageTotals` and `RoleUsage` to `internal/orchestrate/state.go`, plus `Checkpoint.Roles`
  (`json:"roles,omitempty"`) and `Cursor.InFlight` (`json:"in_flight,omitempty"`). The existing checkpoint totals
  (`DurationMS`, `CostUSD`, `HasCost`, and the three token fields) are unchanged, so older `state.json` files still
  read.
- Open task and handoff windows now write a live `Cursor.InFlight`:
  - `beginTask` and `beginHandoff` install a fresh `UsageTotals`.
  - `clearTask` and `clearHandoff` clear it.
  - `addRoleUsage` folds stream usage into the active window, the in-flight aggregate, and the per-role map.
  - `addRoleDuration` records each turn's wall-clock time in the in-flight aggregate and role map.
- `callHarness` now attaches `logWriter` whenever the adapter has a narrator, even with `Observer == nil` (plain mode
  and Herdr panes). Reviewers collect usage too because their streams are now wrapped. An observer without a narrator
  still gets a `logWriter` for live log events.
- `logWriter.emit` always applies usage deltas but sends session, log, and usage events only through a `notify` helper
  that checks for an observer.
- Task checkpoints (`approve`), phase-review fix checkpoints (`checkpointPhaseFix`), and handoff folding
  (`checkpointHandoff`) now copy the open window's `Roles`. Handoff roles are merged into the phase's last checkpoint
  instead of replacing the task's roles.
- Parallel lane landing keeps the breakdown:
  - `laneTotals` merges `Checkpoint.Roles` and any uncheckpointed `saved.InFlight` totals.
  - `addTotals` merges role maps for conflict integration rounds.
  - `saveCheckpoint` writes `totals.roles` onto the landed `phase` checkpoint.
- `cloneLaneState` deep-copies checkpoint `Roles` maps and `InFlight` so a saved lane snapshot never shares a map with
  the live lane.
- Tests:
  - `internal/orchestrate/usage_test.go` covers plain-mode worker and reviewer usage (`Observer == nil`), in-flight
    persistence to `state.json` before a checkpoint, clearing after approval, and parallel lane usage landing on
    `phase-2`/`phase-3`.
  - `internal/orchestrate/lane_totals_internal_test.go` covers checkpoint plus in-flight role folding and `addTotals`
    merging.
  - `fakeHarness` can emit reviewer usage via `reviewerUsage`, and `startRunProfile` now writes to a mutex-safe buffer
    so parallel lanes do not race on the shared output.

## Deviations

- The design named a few symbols that do not exist in this codebase: there is no separate `l.runTurn`/`h.Run` split
  (`callHarness` calls one wrapped `adapter.Run`), `w.r.notify` is `observe`, and `addTaskUsage` became `addRoleUsage`.
  The duration is measured around `adapter.Run`, which covers both headless and Herdr-wrapped adapters. The design's
  Approach section was updated to match.
- The design mentions `checkpointTask`; task checkpoints are written inline in `approve`, and phase-review fixes write
  their own checkpoint in `checkpointPhaseFix`. Both now carry `Roles`.
- Role plumbing needed two extra touch points beyond `laneTotals`: `addTotals` (conflict integration) and
  `saveCheckpoint` (the landed phase checkpoint). Both were updated.
- A data race surfaced while testing parallel landing: the saved lane snapshot shared `Roles` maps and `InFlight` with
  the live lane, so another lane's `save` could marshal a map mid-write. `cloneLaneState` now deep-copies both.
- The test harness itself raced when two lanes wrote usage to one `strings.Builder`; `startRunProfile` now uses a
  mutex-safe buffer.
- `InFlight` is not force-saved inside `callHarness`. It is updated on every usage delta and every turn, and reaches
  `state.json` at the next existing save (round change, blocker stop, approval). The in-flight test asserts this through
  a blocked reviewer stop.

## Open issues

- `Checkpoint.Roles` is optional and absent on older runs. Phase 2 must fall back to the checkpoint's aggregate
  `DurationMS`/`CostUSD`/token fields when `Roles` is empty.
- `Cursor.InFlight` is non-nil only while a task or handoff window is open. It is cleared when that work checkpoints, so
  summing checkpoints plus `InFlight` never double counts. A nil `InFlight` is zero.
- In-flight and checkpoint durations measure different things: a checkpoint's `DurationMS` is the task's wall-clock
  window (begin to approval), while `InFlight.DurationMS` and role durations are the sum of completed turn times. Phase 2
  should present in-flight time as live work, not as a final task duration.
- Role keys are `worker`, `reviewer-1`, `reviewer-2`, and so on. Integration turns and final-gate turns do not get
  per-role entries: an integration round's own worker usage folds into aggregate totals but not `RoleUsage`, and the
  final `final` checkpoint has no `Roles`. Phase 2 must tolerate a missing role rather than assume every dollar has one.
- Handoff reviewer turns run after `clearHandoff`, so their usage is still dropped. This is pre-existing behavior and
  outside this phase's scope; the handoff checkpoint's roles come from the handoff worker turn.
- `laneTotals` also folds `saved.InFlight` for safety, but a lane normally lands with `InFlight` nil because every task
  checkpointed before the lane finished.

## Files touched

- `internal/orchestrate/state.go`
- `internal/orchestrate/task_totals.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/usage_test.go` (new)
- `internal/orchestrate/lane_totals_internal_test.go` (new)

## Next-phase notes

- Phase 2 reads `run.Checkpoints[].roles`, unlanded `run.Group.Lanes[].Checkpoints[].roles`, and
  `Cursor.InFlight` (on the run or a lane). Landed phase checkpoints already contain the merged role map.
- Prefer checkpoint aggregate totals for run/phase cost and tokens, and use `Roles` only for the per-role split. That
  keeps old runs and turns with no role entry accurate.
- `Run.Roles` in the feed is a lineup; do not confuse it with the new `Checkpoint.Roles` usage map.
- Keep `Usage.DurationSeconds` sourced from active duration, and keep `ElapsedSeconds` as the wall-clock span for the
  muted comparison.
- The orchestrator emits usage events only when a narrator exists. Harnesses without one contribute duration but no
  tokens or cost; no estimation is added.

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: failed: 
- Rounds used: 1 of 2
