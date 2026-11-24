## Done

- Added `closing.Prepare`, `Plan.Apply(record)`, `Record`, `Result`, `ForcedSkips`, and `Order`, with one ordered check table that owns the force rules and names every problem's check.
- `change.PlanDone` now takes a `Skips` set and tags each problem with its check name; a missing close-out is forceable, an incomplete one is not; `DonePlan` exposes `WriteADR` and `RemoveChange` so `closing` can refresh indexes between them.
- `Plan.Apply` writes the ADR, refreshes an existing docs index with `gitx.Repo.ProjectName`, removes the change folder, calls `Record`, and resets a `Tree.Worktree` to its pre-close tree on any failure.
- Added `orchestrate.Store.CloseFacts`; `good-vibes done` now uses `CloseFacts`, `Prepare`, `Order`, `ForcedSkips`, and `Apply`, and its old check closures and provenance helpers are gone.
- Added `Prepare` table, force, order, rollback, and index tests plus `done` CLI tests for index refresh and the new `forced:` line; updated the batch problem assertions and added a `CloseFacts` test.

## Deviations

- The design says the `cli` `relSlash` helper goes away. `internal/cli/docs_cmds.go` still uses it, so it stayed in `cli.go`.
- The design says `change.BuildDoneProvenance` becomes package-internal to its one caller. `closing.Prepare` is now that caller, so the function stays exported.
- `autoClose` still runs the ADR id clash directly with a small `autoCloseDocIDClash` helper. That is a compile-level adaptation to the new `DoneOptions`; the next task replaces the whole path.

## Open issues

- `autoClose` must pass `&closing.RunFacts{Base: r.run.Base}` with `Unfinished` false and `GateStage` empty, not a nil `Run`. A nil `Run` skips the run checks but also skips `Worktree.ChangedSince`, so the ADR would lose its `touched` list and fall back to the handoffs.
- `Prepare` scans docs and renders the ADR per slug before any apply, so a batch still prepares every change up front and then applies in dependency order.
- A failing index write in a manual `done` (no `Tree.Worktree`) leaves the ADR and the change folder in place, because rollback only exists inside a run worktree.

## Next-phase notes

- Switch `autoClose` to `SkipReason`, `Prepare`, and `Apply` with a `Record` that snapshots `refs/good-vibes/<slug>/close`, appends the `close` checkpoint from `Result.CommitSubject` and `Result.CommitBody`, calls `Materialize`, and trims the checkpoint on error.
- Use `Result.ADRPath` and `Result.Removed` for `State.Done` and the run summary; delete `autoCloseDocIDClash`, `rollbackAutoClose`, `refreshDocsIndexes`, and the provenance and `PlanDone` calls from `autoclose.go`.
- The docs task should update `docs/reference/commands.md` (done refreshes an existing index; the new `forced:` names), `docs/concepts/change-lifecycle.md` step 6, and `ARCHITECTURE.md`'s code map.

## Commit

Close changes through one module

The manual and automatic close paths each rebuilt the same checks, force rules, provenance, and index refresh. One closing module now owns the recipe and the write order, so `done` also leaves an existing docs index fresh.
