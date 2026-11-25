# Phase 1: Phase 1: One event builder, and the dashboard keeps its verify count

## Done

### Task 1: Add the lane recorder with `Emit`, `Progress`, and the `limits` closure. Build the run lane's recorder before `setup` and route `runner.observe`, `observePhase`, `progress`, `event`, `report`, the `EventState` sends in `save` and `saveLane`, and `complete`'s done event through the right lane's recorder; delete `runner.maxRounds`'s nil guard. Land the failing tests for the verify-count wipe (orchestrate events and the `tui` header) and the group-lane `EventState` cursor first, then the fix and the `Emit` table test. Add "Lane recorder" to `GLOSSARY.md`.

- Added a lane recorder with `Emit`, `Progress`, `Event`, and a `limits` closure that reads the lane's cursor and budgets
  when it sends.
- Built the run lane recorder in `Start` before `setup`, and gave each group lane its own recorder on its store.
- Routed runner `observe`, `observePhase`, `progress`, `event`, `report`, both `EventState` saves, and `complete`'s done
  event through the right lane's recorder.
- Deleted `runner.maxRounds` and its nil guard; run limits fall back to the policy before `setup`.
- Landed the verify-count and group-lane cursor tests, a recorder table test, a TUI header test, updated round-trace
  goldens, and the "Lane recorder" glossary entry.

## Deviations

### Task 1

- The design said every event between the failing `EventVerifyDone` and the next worker turn carries `VerifyFails = 1`.
  The immediate report and feedback events fire before the budget bump, so the test starts at the save that follows the
  failure. Corrected the design's verification wording.
- The design said group recorders register with the runner. They live on `groupProgress` instead, which is the store a
  group lane saves through. Corrected the approach wording.
- `runner.maxRounds` had no callers left, so it was removed rather than kept without its nil guard.
- The whole-repo lint flagged an unrelated `ctx.Err` pre-check in `internal/cli/watch.go`; it now uses a non-blocking
  select with the same behavior.

## Open issues

### Task 1

- The recorder currently owns events and display updates only. Saves, locked cursor writes, usage windows, and stop still
  live on `runner` and `lane` for the later phases.
- `groupProgress.rec` must be set when the store is built. Hand-built test lanes use the lazy `lane.recorder()`, but
  `groupProgress.save` has no fallback.
- Round-trace goldens now carry real `attempt` and `max_verify_fails` values on events that used to send zero.

## Next-phase notes

### Task 1

- Grow `recorder` with `Save`, `Update`, `SaveWith`, the window methods, and `Stop`; move `saveLocked`, `setStep`,
  `settleChecks`, and `updateChecks` onto it.
- Expand `progressSink` to the design's `cursor`, `setStatus`, and `put`, and leave branch/base/head/commit/env on the
  lane.
- Keep `saveLane`'s recorder argument until saves move fully into the recorder.
- The TUI header test folds the recorder's expected sequence; update it if the recorder changes which fields it sends.

## Files touched

- `GLOSSARY.md`
- `internal/cli/watch.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/progress.go`
- `internal/orchestrate/recorder.go`
- `internal/orchestrate/recorder_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/testdata/round_trace/final_gate_verify_fix_review_approve.json`
- `internal/orchestrate/testdata/round_trace/parallel_group_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/phase_review_then_fix_verify_fail.json`
- `internal/orchestrate/testdata/round_trace/task_verify_then_review.json`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint reused, test reused, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 1
