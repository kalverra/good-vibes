# Phase 1: Phase 1: Hold a hosted turn blocked on a dialog

## Done

### Task 1: Hold a blocked hosted worker turn: add `Hold` to the cursor with all four kinds, `implement.wait.timeout` to config, and `harness.Holder` with `Unblocked` on the runner's `roleAdapter`. Replace `takeTurn`'s blocked branch with `holdBlocked`, which saves the markers, waits until the agent clears, the deadline passes, the run deadline passes, or the run halts, and then re-runs the turn through `ResumePending`. Make `settleBeforePrompt` return a held block. Clear a stale `Hold` on resume. Update `docs/reference/run-state.md` (the hold record) and the blocked paragraph in `docs/concepts/orchestrated-runs.md`. Add **Hold** to `GLOSSARY.md`. Amend `ARCHITECTURE.md`: the orchestration paragraph now says a blocked turn is classified and held or stopped, and the Herdr integration diagram shows a hold reaching the panel as well as a stop.

- Added `Hold` to the cursor with the `blocked`, `question`, `pre-check`, and `retry` kinds, plus `implement.wait.timeout` in config, defaults, and the generated config reference.
- Added `harness.Holder` and `roleAdapter.Unblocked`, and changed `settleBeforePrompt` to return an unprompted blocked result instead of an error.
- Replaced `takeTurn`'s blocked branch with `holdBlocked`: it saves `Pending`, `Blocker`, and `Hold`, waits for the agent, the hold deadline, the run deadline, or a run halt, then re-runs the same turn through `ResumePending` under the first deadline.
- A hold that expires stops with today's blocker and pending markers and clears `hold`; `implement.wait.timeout = "0s"` keeps the old immediate stop.
- Cleared stale holds on resume, updated `docs/reference/run-state.md`, `docs/concepts/orchestrated-runs.md`, `GLOSSARY.md`, and `ARCHITECTURE.md`, and added lane and run-level tests.
- Fixed an existing `internal/docs` error assertion to satisfy the repo lint gate.

### Task 2: Hold blocked reviewers and parallel lanes: `takeTurns` holds each blocked reviewer in index order after the batch finishes and folds its result back before settling markers and `resetNothing`. A holding group lane leaves siblings running, and a sibling's stop ends the hold as a halt. Update the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.

- `takeTurns` now lets the whole reviewer batch finish, then holds each blocked reviewer that can wait in place, in index order, and folds the settled result back into its slot before settling markers and running `resetNothing`.
- A held reviewer settles through `ResumePending`, clears `Pending`, `Blocker`, and `Hold`, and keeps its own verdict and session. A hold that times out stops the batch with today's blocked markers.
- A hold ends as a halt when a sibling lane stops the run, and a holding lane leaves sibling lanes free to keep running.
- Updated the parallel-group paragraph in `docs/concepts/orchestrated-runs.md`.
- Added tests for a held reviewer, several holds in index order, an expired batch hold, and a sibling halt beside a holding lane.

## Deviations

None.

## Open issues

### Task 1

- `canHold` deliberately refuses a hosted request file for now, so that path still stops. Phase 2 replaces it with the `question` hold.
- `takeTurns`, reviewer batches, and parallel lanes still stop on a block. Task 2 moves them onto the same hold path; `haltSignal` is already in place for the sibling-stop case.

### Task 2

- `canHold` still refuses a hosted request file, so a reviewer or worker that asks a question still stops. Phase 2 replaces that with the `question` hold.

## Next-phase notes

### Task 1

- `resumePending` now reads only the saved `Pending`, not the resume-plan flag, so an in-process hold settles its prompt exactly once. Keep that behavior when Phase 2 adds `Answered`.
- `saveHold` emits `EventState` itself because `SaveWith` skips the state trigger; a hold can last minutes and a live display needs the save.
- `Hold.Since` and `Until` are saved by the lane that holds, so Phase 4 can word a hold and a stopped blocker from the same cursor.

### Task 2

- Every batch hold already goes through `holdBlocked`, so Phase 2 should extend that loop for `Answered` rather than add a second batch path.
- Batch reviewers are held one at a time in index order, so the single cursor `Blocker`/`Hold` slot is never shared by two live holds. Keep that rule when adding question holds.
- `TestHoldEndsWhenRunHalts` shows how to build a sibling lane with a `groupProgress` store over a shared worktree; reuse it for further lane-coordination tests.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/docs/adopt-existing-repo.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/config/config.go`
- `internal/config/defaults.toml`
- `internal/docs/docs_test.go`
- `internal/harness/harness.go`
- `internal/orchestrate/blocker_test.go`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/hold_internal_test.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/turn.go`
- `internal/runner/core_test.go`
- `internal/runner/hold_test.go`
- `internal/runner/runner.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 1.4s, lint 4.6s, markdown 0s, test 1m4.4s, test-runs 1m21.1s, tidy 0s, docs 500ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
