# Phase 3: Phase 3: Close through one module

## Done

### Task 3: Add `closing.Prepare`, `Plan.Apply`, `Record`, `ForcedSkips`, and `Order` with the check table; change `change.PlanDone` to take a skip set and name each problem's check; add `orchestrate.Store.CloseFacts`; switch `good-vibes done` to them, which also refreshes an existing docs index; cover the table, force, and index refresh through `Prepare` and the `done` CLI tests

- Added `closing.Prepare`, `Plan.Apply(record)`, `Record`, `Result`, `ForcedSkips`, and `Order`, with one ordered check table that owns the force rules and names every problem's check.
- `change.PlanDone` now takes a `Skips` set and tags each problem with its check name; a missing close-out is forceable, an incomplete one is not; `DonePlan` exposes `WriteADR` and `RemoveChange` so `closing` can refresh indexes between them.
- `Plan.Apply` writes the ADR, refreshes an existing docs index with `gitx.Repo.ProjectName`, removes the change folder, calls `Record`, and resets a `Tree.Worktree` to its pre-close tree on any failure.
- Added `orchestrate.Store.CloseFacts`; `good-vibes done` now uses `CloseFacts`, `Prepare`, `Order`, `ForcedSkips`, and `Apply`, and its old check closures and provenance helpers are gone.
- Added `Prepare` table, force, order, rollback, and index tests plus `done` CLI tests for index refresh and the new `forced:` line; updated the batch problem assertions and added a `CloseFacts` test.

### Task 4: Switch `runner.autoClose` to `SkipReason`, `Prepare`, and `Apply` with a `Record` that snapshots the close checkpoint and calls `orchestrate.Materialize`; delete `autoCloseDocIDCheck`, `rollbackAutoClose`, and `refreshDocsIndexes`; cover rollback on a failing `Record` and the handoff provenance fallback

- `runner.autoClose` now calls `closing.SkipReason`, `closing.Prepare`, and `Plan.Apply` with a `Record` that snapshots `refs/good-vibes/<slug>/close`, appends the close checkpoint, and calls `r.materialize`, trimming the in-memory checkpoint when the commit write fails.
- `Apply` owns the worktree rollback, so `autoCloseDocIDCheck`, `rollbackAutoClose`, `refreshDocsIndexes`, and the worktree-local `relSlash` are deleted.
- `State.Done` takes `Result.ADRPath`, and `Result` supplies the checkpoint's subject and body.
- Added `TestRunAutoCloseRollsBackOnRecordError`, where a locked close ref fails the Record after the ADR and folder removal, and `TestPrepareFallsBackToHandoffFilesTouched` for an unreachable diff base.

### Task 5: Docs: amend `ARCHITECTURE.md` "Code map" (Entry and flow, plus Orchestration and adapters) to show `closing` as the one module `cli` and `orchestrate` call to close a change; update `docs/reference/commands.md` (`done` refreshes the docs index, the new `forced:` names) and `docs/concepts/change-lifecycle.md` step 6; add a `Close state` term to `GLOSSARY.md` if the code coins it

- `ARCHITECTURE.md`'s code map now shows `closing` in both the entry-and-flow and orchestration diagrams, with prose naming it as the one module `cli` and `orchestrate` call to close a change.
- `docs/reference/commands.md` says `done` refreshes an existing docs index, lists the five checks `--force` skips on its `forced:` line, and names the checks `--force` cannot skip.
- `docs/concepts/change-lifecycle.md` step 6 adds the index refresh and the `--force` rules.
- `GLOSSARY.md` gains a `Close state` term, distinct from `Close-out`, with the saved statuses, the run's `close` field, and the saved task counts.

## Deviations

### Task 3

- The design says the `cli` `relSlash` helper goes away. `internal/cli/docs_cmds.go` still uses it, so it stayed in `cli.go`.
- The design says `change.BuildDoneProvenance` becomes package-internal to its one caller. `closing.Prepare` is now that caller, so the function stays exported.
- `autoClose` still runs the ADR id clash directly with a small `autoCloseDocIDClash` helper. That is a compile-level adaptation to the new `DoneOptions`; the next task replaces the whole path.

### Task 4

None. The Record calls `r.materialize`, the thin wrapper around `orchestrate.Materialize` that already picks the configured sign mode and task grouping.

### Task 5

None. The glossary entry is an addition the high-level guard permits without amending `glossary`.

## Open issues

### Task 3

- `autoClose` must pass `&closing.RunFacts{Base: r.run.Base}` with `Unfinished` false and `GateStage` empty, not a nil `Run`. A nil `Run` skips the run checks but also skips `Worktree.ChangedSince`, so the ADR would lose its `touched` list and fall back to the handoffs.
- `Prepare` scans docs and renders the ADR per slug before any apply, so a batch still prepares every change up front and then applies in dependency order.
- A failing index write in a manual `done` (no `Tree.Worktree`) leaves the ADR and the change folder in place, because rollback only exists inside a run worktree.

### Task 4

- A failing Record trims the checkpoint slice but leaves the snapshot ref at the rolled-back tree. The next close overwrites the ref, and `done` deletes `refs/good-vibes/<slug>/`, so it is stale bookkeeping only.
- The new rollback test creates a loose-ref lock file to fail `update-ref`, so it assumes the files ref backend.
- A manual `done` still has no rollback when the docs index write fails, because it has no `Tree.Worktree`; that gap is unchanged from task 3.

## Next-phase notes

### Task 3

- Switch `autoClose` to `SkipReason`, `Prepare`, and `Apply` with a `Record` that snapshots `refs/good-vibes/<slug>/close`, appends the `close` checkpoint from `Result.CommitSubject` and `Result.CommitBody`, calls `Materialize`, and trims the checkpoint on error.
- Use `Result.ADRPath` and `Result.Removed` for `State.Done` and the run summary; delete `autoCloseDocIDClash`, `rollbackAutoClose`, `refreshDocsIndexes`, and the provenance and `PlanDone` calls from `autoclose.go`.
- The docs task should update `docs/reference/commands.md` (done refreshes an existing index; the new `forced:` names), `docs/concepts/change-lifecycle.md` step 6, and `ARCHITECTURE.md`'s code map.

### Task 4

- The remaining phase 3 docs task still owns `docs/reference/commands.md`, `docs/concepts/change-lifecycle.md` step 6, and `ARCHITECTURE.md`'s code map.
- Keep passing `&closing.RunFacts{Base: r.run.Base}` from auto-close. A nil Run skips `Worktree.ChangedSince` and the ADR loses its diff-based `touched` list.

### Task 5

- This is the last task in phase 3. `good-vibes docs lint` and `good-vibes check` both pass with the edited docs.
- `docs/concepts/orchestrated-runs.md` already described auto-close refreshing docs indexes, so it needed no edit.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/change-lifecycle.md`
- `docs/reference/commands.md`
- `internal/change/closeout.go`
- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/done.go`
- `internal/closing/prepare.go`
- `internal/closing/prepare_test.go`
- `internal/orchestrate/autoclose.go`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs 1.3s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
