## Done

- `runner.autoClose` now calls `closing.SkipReason`, `closing.Prepare`, and `Plan.Apply` with a `Record` that snapshots `refs/good-vibes/<slug>/close`, appends the close checkpoint, and calls `r.materialize`, trimming the in-memory checkpoint when the commit write fails.
- `Apply` owns the worktree rollback, so `autoCloseDocIDCheck`, `rollbackAutoClose`, `refreshDocsIndexes`, and the worktree-local `relSlash` are deleted.
- `State.Done` takes `Result.ADRPath`, and `Result` supplies the checkpoint's subject and body.
- Added `TestRunAutoCloseRollsBackOnRecordError`, where a locked close ref fails the Record after the ADR and folder removal, and `TestPrepareFallsBackToHandoffFilesTouched` for an unreachable diff base.

## Deviations

None. The Record calls `r.materialize`, the thin wrapper around `orchestrate.Materialize` that already picks the configured sign mode and task grouping.

## Open issues

- A failing Record trims the checkpoint slice but leaves the snapshot ref at the rolled-back tree. The next close overwrites the ref, and `done` deletes `refs/good-vibes/<slug>/`, so it is stale bookkeeping only.
- The new rollback test creates a loose-ref lock file to fail `update-ref`, so it assumes the files ref backend.
- A manual `done` still has no rollback when the docs index write fails, because it has no `Tree.Worktree`; that gap is unchanged from task 3.

## Next-phase notes

- The remaining phase 3 docs task still owns `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md` step 6, and `ARCHITECTURE.md`'s code map.
- Keep passing `&closing.RunFacts{Base: r.run.Base}` from auto-close. A nil Run skips `Worktree.ChangedSince` and the ADR loses its diff-based `touched` list.

## Commit

Close runs through one module

Auto-close now shares the same check, apply, and provenance path as manual
done, so a run cannot close a change with a different recipe. Rollback lives
in Apply, which removes the run-only copy that could drift from it.
