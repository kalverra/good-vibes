# Phase 2: Phase 2: The recorder owns saving and the usage window

## Done

### Task 2: Move saving into the recorder: `Save`, `Update`, and `SaveWith` with the `r.mu` → `windowMu` order, and the window methods with `windowMu` held across the encode. Split `laneProgress` into `progressSink` and `laneBranch`, delete `saveLocked`, `runner.saveLane`, and the hand-taken `r.mu` in `setStep`, `settleChecks`, and `updateChecks`. Make `runner.save` call the run lane recorder. Add the race test for reviewers recording while the lane saves and the lock-checking observer test.

- The lane recorder now owns `Save`, `Update`, `SaveWith`, and the usage window (`BeginWindow`, `CloseWindow`,
  `ClearWindow`, `Record`, `RecordTurn`). It holds `r.mu` then `windowMu`, refreshes the open window, copies the lane
  into the record, and encodes while both are held; `EventState` is sent after unlocking.
- Split `laneProgress` into `progressSink` (`cursor`, `setStatus`, `put`) and `laneBranch` (branch, base, head, commit,
  env profile). Deleted `saveLocked`, `runner.saveLane`, and both store `save` methods.
- Removed the hand-taken `r.mu` from `setStep`, `settleChecks`, and `updateChecks`. `updateChecks` now runs its row
  mutation and encode through `SaveWith`; `runner.save` delegates to the run lane recorder.
- Added a `-race` test that records reviewer usage while the lane saves, and a lock-checking observer test that drives
  `Save`, `SaveWith`, `updateChecks`, and a group lane save and proves no event is sent under `r.mu`.

## Deviations

### Task 2

- `progressSink.put` returns an error so a group save keeps `saveLane`'s "run has no group lane to save" guard.
- `SaveWith` sends no `EventState`. The design only documents `Save` sending it, and a verify with parallel checks
  would otherwise reload a display once per check. `updateChecks` keeps its old quiet save; `saveStep` stays
  `setStep` + `save`, so it still sends the state trigger it sent before.
- A lane keeps one `store` field of a combined `laneStore` interface rather than a separate branch field, so test lanes
  still set one field. Corrected the design's `put` signature and noted the split.

## Open issues

### Task 2

- Stop still lives on `runner.stop` and `lane.stop` and takes `r.mu` by hand. It also refreshes only the run lane's
  window, so a group lane's in-flight duration is not saved at a stop yet.
- Group recorders are not registered with the runner, because nothing outside a group lane needs them until stop.
- Cursor writes other than the moved ones (`Verify`, `Pending`, `Sessions`, checkpoints) still happen without `r.mu`, as
  they did before this change.

## Next-phase notes

### Task 2

- Move stop to `recorder.Stop`, register each live group recorder with the runner, and have halt take `r.mu`, then each
  recorder's `windowMu`, refresh every window, and encode once.
- `recorder.snapshotWindow` and `recorder.windowOpen` are unexported helpers Stop can reuse.
- `groupProgress` no longer has a `rec` field; build and register group recorders where the halt can see them.

## Files touched

- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/recorder.go`
- `internal/orchestrate/recorder_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint reused, changed: internal/orchestrate/recorder_internal_test.go, test 1m1.8s, docs 2.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
