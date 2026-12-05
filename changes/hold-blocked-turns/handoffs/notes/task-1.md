# Task 1 note

## Done

- Added `Hold` to the cursor with the `blocked`, `question`, `pre-check`, and `retry` kinds, plus `implement.wait.timeout` in config, defaults, and the generated config reference.
- Added `harness.Holder` and `roleAdapter.Unblocked`, and changed `settleBeforePrompt` to return an unprompted blocked result instead of an error.
- Replaced `takeTurn`'s blocked branch with `holdBlocked`: it saves `Pending`, `Blocker`, and `Hold`, waits for the agent, the hold deadline, the run deadline, or a run halt, then re-runs the same turn through `ResumePending` under the first deadline.
- A hold that expires stops with today's blocker and pending markers and clears `hold`; `implement.wait.timeout = "0s"` keeps the old immediate stop.
- Cleared stale holds on resume, updated `docs/reference/run-state.md`, `docs/concepts/orchestrated-runs.md`, `GLOSSARY.md`, and `ARCHITECTURE.md`, and added lane and run-level tests.
- Fixed an existing `internal/docs` error assertion to satisfy the repo lint gate.

## Deviations

None.

## Open issues

- `canHold` deliberately refuses a hosted request file for now, so that path still stops. Phase 2 replaces it with the `question` hold.
- `takeTurns`, reviewer batches, and parallel lanes still stop on a block. Task 2 moves them onto the same hold path; `haltSignal` is already in place for the sibling-stop case.

## Next-phase notes

- `resumePending` now reads only the saved `Pending`, not the resume-plan flag, so an in-process hold settles its prompt exactly once. Keep that behavior when Phase 2 adds `Answered`.
- `saveHold` emits `EventState` itself because `SaveWith` skips the state trigger; a hold can last minutes and a live display needs the save.
- `Hold.Since` and `Until` are saved by the lane that holds, so Phase 4 can word a hold and a stopped blocker from the same cursor.

## Commit

feat(orchestrate): hold a blocked hosted turn

A hosted agent blocked in its pane now waits in place while a person answers instead of stopping the run. The wait is bounded by implement.wait.timeout and ends as today's stop with the same blocker and pending markers.
