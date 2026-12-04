# Task 4 note

## Done

- `gate.Run` decides which reading checks run before it snapshots, and takes the before and after `Snapshot` only when at least one reader will run. With no reader, `Moved` stays nil and the gate starts no `git status` processes.
- Skipped readers are still reported after the base snapshot, so a progress callback cannot write between the fixing checks and the measured tree.
- `recordChangeCopy` collects the change folder's files and hashes them in one `git hash-object -- <paths...>` call through a new `gitx.HashObjects`, mapping the output lines back to the paths by position.
- `TestRunSkipsReaderSnapshotsWhenNoReaderRuns` counts `git status` processes with a PATH shim, `TestHashObjectsHashesEveryPathInOneCall` pins one call for many paths and zero for an empty list, and `TestRecordChangeCopyHashesEveryFile` covers one file, two files, and a file with a space in its name.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The run-level budget test is still to come in this phase. The gate test's `countGitStatusCalls` shim is local to `internal/gate`; Phase 3's lower budgets assume this task removes two `git status` processes from every gate that has no reader.

## Commit

perf(gate): skip unread snapshots and batch hashes

The gate paid for two `git status` snapshots even when no reading check ran, and the change copy started one `hash-object` per file. Both now skip work whose answer nobody reads, so a run starts fewer git processes per start and per gate.
