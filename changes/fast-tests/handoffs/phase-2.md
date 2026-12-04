# Phase 2: Phase 2: Skip git calls whose answer nobody reads

## Done

### Task 3: Write the pre-turn tree only for path turns and reviewer batches, document `turnResult.before` accordingly, and update the worker policy test

- `snapshotTurn` writes the worktree tree only for `touchPath` and `touchNothing`; a `touchWork` guard now reads just the head and the design text.
- `turnResult.before` and `turnGuard.before` are documented as set for path turns and reviewer batches only.
- `TestTakeTurnWorkerPolicy` asserts the worker turn reports no `before`, and `TestTakeTurnPathPolicy` pins that a path turn still reports one. Tick and commit reversion coverage is unchanged.

### Task 4: Take the gate's before and after status snapshots only when a reading check runs, and hash the change copy's files in one `hash-object` call

- `gate.Run` decides which reading checks run before it snapshots, and takes the before and after `Snapshot` only when at least one reader will run. With no reader, `Moved` stays nil and the gate starts no `git status` processes.
- Skipped readers are still reported after the base snapshot, so a progress callback cannot write between the fixing checks and the measured tree.
- `recordChangeCopy` collects the change folder's files and hashes them in one `git hash-object -- <paths...>` call through a new `gitx.HashObjects`, mapping the output lines back to the paths by position.
- `TestRunSkipsReaderSnapshotsWhenNoReaderRuns` counts `git status` processes with a PATH shim, `TestHashObjectsHashesEveryPathInOneCall` pins one call for many paths and zero for an empty list, and `TestRecordChangeCopyHashesEveryFile` covers one file, two files, and a file with a space in its name.

### Task 5: Add the run-level git budget test with a counting `git` shim on `PATH`, pinned to the measured count

- `TestRunGitBudget` drives one fixed single-phase, two-task run (`runTwoTaskPhaseDesign`, one reading `true` check, closeout off) and pins it at 75 git processes.
- A `countGitCalls` helper puts a POSIX `git` shim first on `PATH` with `t.Setenv`, appends one byte per process, and forwards to the real git. The test is non-parallel and skips on Windows.
- The shim counts every git process the run starts, not just calls through `gitx`, so a call added anywhere in the run loop moves the count.
- Checked the guard bites: a temporary extra `Head` lookup in the task loop raised the count to 78 and failed the test; the edit was reverted.

## Deviations

### Task 5

The shim goes on `PATH` after `newRunProjectWithDesign` finishes and before `startRun`. The budget therefore covers the run loop, not the fixture's own `git init`/`add`/`commit`, which keeps it stable against setup changes and still fails on any new loop call.

## Open issues

None.

## Next-phase notes

### Task 3

The gate snapshot and change-copy work in the next task is independent of this change. Closeout already uses a path turn, so its `firstBefore` reset still sees a tree.

### Task 4

The run-level budget test is still to come in this phase. The gate test's `countGitStatusCalls` shim is local to `internal/gate`; Phase 3's lower budgets assume this task removes two `git status` processes from every gate that has no reader.

### Task 5

Phase 3 lowers `runGitBudget` (currently 75) to the measured count once ref reads stop starting git. `assert.LessOrEqual` lets a later phase rewrite the constant without changing the test shape.

## Files touched

- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/gitx/land.go`
- `internal/gitx/land_test.go`
- `internal/orchestrate/budget_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/turn.go`
- `internal/orchestrate/turn_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: lint 1.7s, test 1m10.1s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
