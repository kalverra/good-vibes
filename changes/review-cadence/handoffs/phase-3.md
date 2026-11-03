# Phase 3 handoff: Worker test rule and verify log names

## Done

- `renderWorker()` now tells the worker to run only the package tests it touches, with `go test ./internal/tui/` as the
  example, and never `go test ./...` or `-count=1` while iterating.
- `renderPhaseFix()` carries the same rule, so phase fix turns get the same guidance.
- `runVerify()` takes the task number and review scope. `verifyLogName()` builds `verify-p<phase>-t<task>-r<round>.log`
  for a task turn and `verify-p<phase>-review-r<round>.log` for a phase review fix round, so no step overwrites another
  step's output.
- Task verifies pass the global task number; phase fix verifies pass `review`.
- Added `TestVerifyLogName` for both name shapes.
- Extended `TestRenderWorkerAndReviewer` to assert the new rule, the example, and the `-count=1` ban. Added
  `TestRenderPhaseFixRules` for the phase fix prompt.
- Added `TestRunVerifyLogsAreNamedByStep`: a full run with two verified tasks in the same round leaves
  `verify-p1-t1-r1.log` and `verify-p2-t3-r1.log`, and the old `verify-r1.log` is gone.
- `TestRunPhaseCadenceBlockerFixRound` now checks the phase fix round writes `verify-p1-review-r2.log`.
- `TestRunVerifyFailureSendsFeedback` reads `verify-p1-t1-r1.log`.
- Documented both log names, with concrete examples, under "Stopping and observing" in
  `docs/concepts/orchestrated-runs.md`.

## Deviations

- Verify logs use the global task number, the same numbering as `worker-p<t>` and `review-p<t>` logs, rather than the
  task's position within the phase. The design said `<task>` without saying which number.
- The targeted-test rule already existed in `renderWorker` and `renderPhaseFix` from an earlier phase, but in weaker
  wording that only mentioned "targeted package tests". This phase replaced it with the design's exact rule in both
  prompts instead of adding a second, overlapping rule.
- The docs paragraph gives concrete file-name examples (`verify-p2-t3-r1.log`, `verify-p1-review-r1.log`) on top of the
  named patterns, so the naming scheme is clear without reading the code.

## Open issues

- Phase 4 has not started. The TODO parser still requires a `Docs:` task, and both design skills still describe
  horizontal task splits.
- Verify logs from runs that started before this phase used `verify-r<round>.log`. The docs describe only the current
  names, and no migration reads old logs.
- A phase review resumed after a non-blocker stop still re-runs with an empty verify output unless a fix turn runs
  first. This carried over from Phase 1.
- The verify log name has no handoff step. If handoff verification ever runs, `verifyLogName` needs a scope for it.

## Files touched

- `internal/orchestrate/prompt.go`
- `internal/orchestrate/session.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- Phase 4 lets phases drop `Docs: none` tasks. Several loop fixtures use those tasks, including the skip tests and
  `TestRunVerifyLogsAreNamedByStep`, whose log names depend on the current task layout. Update the fixtures and the
  expected global task numbers when the parser allows a phase without a docs task.
- Keep `renderWorker` and `renderPhaseFix` rules aligned as Phase 4 changes the design guidance.
- `verifyLogName` and `TestVerifyLogName` are the place to extend if a new verify step gets its own log.

## Run log

- Mode: balanced
- Checkpoints: task-7, task-8
- Verify: passed
- Rounds used: 1 of 3
