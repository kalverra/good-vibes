# Phase 4: Phase 4: Re-sync at ship time and the ship summary

## Done

### Task 6: Add `orchestrate.Resync` as the `resync` gate stage (worktree from the branch, sync, integration round, final verify, materialize) and call it from `cli.ship` when the base moved, retrying once before falling back to the landing screen.

- Added `orchestrate.Resync` and `GateStageResync`. It reopens the run worktree from its branch, runs the existing sync and integration round, runs the final verify without review, then replays and removes the worktree and marks the run done.
- `cli.ship` syncs a done run before the recipe when the base moved, retries the stage once, and falls back to the landing screen after a second move.
- A stopped resync keeps its stage. `complete` resumes it before the auto-close short circuit. An auto-closed run reads the design from the main tree and writes resync notes to the worktree run folder, so the resync snapshot does not re-add the change folder.
- `status`, `watch`, and the dashboard map `resync` to working; `docs/reference/run-state.md` names the stage.
- Tests cover a clean sync and verify, no base move, a conflict through an integration round, a verify failure and resume, an auto-closed conflict, and `ship` resyncing then fast-forwarding `main`.

### Task 7: Add the ship section to `BuildReport` and `summary.md`, and print the run report once, after `ship`. Update the run summary section of `docs/concepts/orchestrated-runs.md`.

- `orchestrate.Report` carries a `Ship` section built from `Run.Sync` and the new `Run.Ship`: the base sync tips with resolved and folded files, the branch's commit count and signature state, and the result (merged base tip, checkout or kept branch, pushed base). A PR-only recipe keeps using the existing `pr` row.
- `BuildSummary` renders the same ship section after the final gate. Before ship it names the sync and planned recipe; `cli.ship` records `Run.Ship`, saves it, and rewrites the run-folder summary with the concrete result.
- `cli.ship` tracks each step's outcome in `landSession` (signed, merged head and branch, checkout, push, kept) and records it for every ship path, including `ask` and the no-terminal fallback.
- `runOrchestrated` now prints the run report once, after `ship` returns, so a resync, a merge, and the summary path share one card.
- The run summary section of `docs/concepts/orchestrated-runs.md` names the Ship section and the report order.

## Deviations

### Task 6

- The design says "Run final verify (no review)." It runs once rather than through the fix-round loop: a fix turn would leave an uncheckpointed tree that `Store.Materialize` refuses, and the design's step 4 only names materialize. A failure stops the run and a resume reruns verify.
- `Resync` returns `(*Run, bool, error)` instead of the design's prose `Resync(ctx, run)` signature, so `ship` can tell whether the base moved and drive the one retry.
- The design does not cover an auto-closed run, whose worktree change folder is gone. The resync reads the design from the main tree and routes integration notes to the worktree run folder; the sync snapshot stays free of the change folder.
- `runview.finalState` and `dashboard.isActiveFinalStage` needed a `resync` case so a resumed resync does not read as an unstarted final gate.

### Task 7

- The change-folder `summary.md` cannot carry the concrete result. It is folded into the last checkpoint before ship runs, and editing it after a landing would leave a dirty main checkout. The run-folder copy is refreshed; the change-folder copy keeps the sync and the planned recipe. The design's Ship summary paragraph is corrected to say this.
- The design lists the PR URL as part of the result. The report already had a `pr` row, so a PR-only recipe leaves the ship result line empty; the summary prints `Pull request: #<n> <url>` instead of duplicating the row.
- `Run.Ship` is a new saved field, which the design did not name. `BuildReport` and `BuildSummary` are pure, so the recipe's outcome has to be recorded on the run; it also lets `status` and future views read it.
- `askShip` and `shipRecipe` now return the `landSession`, and `recordShip` runs after each path. Without that, the `ask` screen and the terminal prompt would have no outcome to save.

## Open issues

### Task 6

- The retry checks the base twice before `replayForLanding` and the recipe. A base move during signing or the merge itself is not re-read, so `gitx.MergeBranch` could still create a merge commit instead of falling back.
- A resync verify command that writes files makes `Store.Materialize` refuse, because the worktree no longer matches the last checkpoint. The run stops resumable; a person must discard or commit the edit.
- Each resume of a stopped resync overwrites `verify-resync-a1.log`, because the single verify does not spend a gate attempt.

### Task 7

- Signature state comes from `implement.commit` at ship time (or a `sign` step), not from the commits themselves. A real-commit run whose config changed from `sign` to `unsigned` between start and ship would report unsigned.
- A partially blocked recipe records what ran, but not why it stopped. The next-steps output still names the command that finishes it.
- The run-folder summary is the only copy with the final result after an auto-closed or merged run. The branch's copy keeps the planned recipe, which is accurate for what landed before ship.

## Next-phase notes

### Task 6

- The ship report can read `Run.Sync` (`From`, `To`, `Folded`, `Resolved`), `Run.Checkpoints`, and `BranchHead` for the sync, commit count, and signature state.
- `printRunReport` still runs before `ship`; the next task moves it after so the one report shows the resync and the ship result.
- `Run.Gate.Checks` holds the resync verify rows, so the report can reuse it after a stopped or finished resync.

### Task 7

- Phase 4 is complete. Close the change with `gv-close`.
- `buildShipReport` in `internal/orchestrate/ship_report.go` is the one place that turns `Run.Sync` and `Run.Ship` into report data; a new view should read it rather than re-deriving the wording.
- `RefreshRunSummary` replaces a section by its `## Ship` heading, so a section added after it keeps its place.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/run-state.md`
- `internal/cli/implement.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/cli/ship_resync_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/report.go`
- `internal/orchestrate/report_build_test.go`
- `internal/orchestrate/resync.go`
- `internal/orchestrate/resync_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/ship_report.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`
- `internal/orchestrate/sync.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/report.go`
- `internal/tui/report_test.go`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: lint 8s, test 1m11.8s, docs 1.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
