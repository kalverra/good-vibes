## Done

- Added `Digest.Timetable` with a run summary, a task summary, per-phase and per-task rows, per-check timing, and per-review-scope outcomes.
- Tasks and phases now carry wall, worker, verify, and derived `other` time; `other` is wall minus worker minus verify and is labeled review plus overhead.
- Verify logs are read through `gate.ParseLog`; task, phase, and final time is attributed by file name, and reused or skipped checks count as gates but contribute no time.
- The text output prints the verify-time table and the task-time line after the cluster table.
- The fixture gained worker role usage, a second verify log with a reused and a skipped check, and a timed stopped run.

## Deviations

- A summary's `other` is the residual of the median wall, worker, and verify, clamped at zero, rather than a separate median. Four independent medians did not add and showed a misleading `other` of 2.4s next to a wall of 4m14s. Raw samples still keep the exact subtraction.
- Run totals exclude stopped runs, but per-task and per-phase samples include a stopped run's finished tasks. The design only says run totals are swamped by a stopped run's idle gap.
- The design context says reviewer turn time is not saved for any harness. Final checkpoints do record `reviewer-*` role time, so the final stage's `other` includes it; task and phase review time is still unrecorded. Worker time stays `usage.roles.worker` as designed.
- The fixture's stopped run now has a timed checkpoint, so coverage reports 4 of 4 runs with task timing. `TestBuildCoverage` was updated.

## Open issues

- `CheckTiming` holds gates, pass, fail, skip, and reuse across every scope. `defer-check` will need per-task and per-phase gate counts and must extend it or carry the counts from `readVerifyLog`.
- Verify logs with names the parser does not know, such as `verify-rN.log` and `verify-integrate-panel-rN.log`, count in the check table and the run verify total but in no task, phase, or final sum.
- In real history some worker windows overlap the previous checkpoint, so a raw sample's `other` can be negative. Summaries clamp the residual instead of showing a negative bucket.
- A handoff verdict with `verdict: approve` and a nit is counted as a rejection because `ParseVerdict.Approved` requires no issues.

## Next-phase notes

- `Timetable.samples` holds unexported `timingSample` records with run, change, scope, phase, task, wall, worker, verify, other, and rounds. The `rounds` value is the highest review attempt from review file names.
- The fixture check table currently has test at 2 gates and 6.1s, lint with one reuse, and docs with one skip. A failing check that reaches the final gate still needs to be added for `defer-check`.
- Real history builds in about 0.4s: 78 runs, 1706 gates, 27 KB digest, 76 done runs in the run summary.
- The text table's run count is `Coverage.RunsWithVerifyLogs`, so a legacy log with no `###` headers still counts as a run even though it adds no gates.

## Commit

Add run timetable to analysis digest

The digest now says where verify and task time went, so speed advice can rest on records instead of guesswork. Runs without timing stay in coverage only, and stopped runs stay out of the run totals.
