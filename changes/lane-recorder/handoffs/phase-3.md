# Phase 3: Phase 3: Stop through the recorder and refresh every live window

## Done

### Task 3: Replace `lane.stop`, `lane.stopContext`, `runner.stop`, and `runner.stopContext` with `recorder.Stop` and one `stopReason`. Register group recorders with the runner while their lane lives, and make the halt refresh every live window into the record and send `EventStopped` from the stopping lane. Add the stop-during-a-group test. Reword the in-flight paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` to say a stop refreshes every lane's window, adding no net lines.

- Moved stop onto `recorder.Stop`. It marks the lane stopped, saves it, and calls `runner.halt`; `lane.stop`,
  `lane.stopContext`, `runner.stop`, and `runner.stopContext` are gone, and one `stopReason(ctx)` names an ended context.
- `halt` keeps the first-reason-wins rule. Under `r.mu` it refreshes every live recorder's window through
  `recorder.refreshInto`, copies only that window into the lane's run-record entry, encodes once, and sends
  `EventStopped` from the stopping lane.
- Group recorders register with the runner around `runPhase` in `runLanes`, so a stop sees every lane that is running.
- Added `TestRunParallelGroupStopRefreshesEveryLaneWindow`: one lane fails mid-task with the clock advanced, and the
  record saved at the stop carries both lanes' 3000 ms windows plus an `EventStopped` naming lane 1.
- Reworded the `in_flight` paragraph and the "If a lane stops" line in `docs/concepts/orchestrated-runs.md` with no net
  line change.

## Deviations

### Task 3

- The design's `runner.halt(reason)` gained a `from *recorder` argument so the halt can emit from the stopping lane.
  Corrected the design's Stop paragraph.
- `snapshotWindow` went away instead of being reused. `refreshInto` refreshes and copies the window in one `windowMu`
  hold, so the halt never refreshes without also writing the run record. `cloneUsage` now serves both that copy and
  `cloneLaneState`.

## Open issues

### Task 3

- A lane that finds the run halted at its loop top still sets its own status and saves directly, outside
  `recorder.Stop`. That keeps a late lane from joining the first-reason race; it is not a second stop path.
- `recorder.Stop` sends an `EventState` through its own save before the halt sends `EventStopped`. The halt still
  encodes the run only once.

## Next-phase notes

### Task 3

- This is the last phase. No follow-on work is needed before close.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/export_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/recorder.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 7.7s, test 1m2.4s, docs 900ms; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
