# Task 5 note

## Done

- `TestRunGitBudget` drives one fixed single-phase, two-task run (`runTwoTaskPhaseDesign`, one reading `true` check, closeout off) and pins it at 75 git processes.
- A `countGitCalls` helper puts a POSIX `git` shim first on `PATH` with `t.Setenv`, appends one byte per process, and forwards to the real git. The test is non-parallel and skips on Windows.
- The shim counts every git process the run starts, not just calls through `gitx`, so a call added anywhere in the run loop moves the count.
- Checked the guard bites: a temporary extra `Head` lookup in the task loop raised the count to 78 and failed the test; the edit was reverted.

## Deviations

The shim goes on `PATH` after `newRunProjectWithDesign` finishes and before `startRun`. The budget therefore covers the run loop, not the fixture's own `git init`/`add`/`commit`, which keeps it stable against setup changes and still fails on any new loop call.

## Open issues

None.

## Next-phase notes

Phase 3 lowers `runGitBudget` (currently 75) to the measured count once ref reads stop starting git. `assert.LessOrEqual` lets a later phase rewrite the constant without changing the test shape.

## Commit

test(orchestrate): pin a run's git budget

Every git process a run starts costs a spawn, so the process count is the run's wall time. Pinning one fixed two-task run catches a new call in the loop before it spreads, and Phase 3 will lower the same number.
