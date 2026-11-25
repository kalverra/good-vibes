# Task 6: Add `orchestrate.Resync` as the resync gate stage

## Done

- Added `orchestrate.Resync` and `GateStageResync`. It reopens the run worktree from its branch, runs the existing sync and integration round, runs the final verify without review, then replays and removes the worktree and marks the run done.
- `cli.ship` syncs a done run before the recipe when the base moved, retries the stage once, and falls back to the landing screen after a second move.
- A stopped resync keeps its stage. `complete` resumes it before the auto-close short circuit. An auto-closed run reads the design from the main tree and writes resync notes to the worktree run folder, so the resync snapshot does not re-add the change folder.
- `status`, `watch`, and the dashboard map `resync` to working; `docs/reference/run-state.md` names the stage.
- Tests cover a clean sync and verify, no base move, a conflict through an integration round, a verify failure and resume, an auto-closed conflict, and `ship` resyncing then fast-forwarding `main`.

## Deviations

- The design says "Run final verify (no review)." It runs once rather than through the fix-round loop: a fix turn would leave an uncheckpointed tree that `Store.Materialize` refuses, and the design's step 4 only names materialize. A failure stops the run and a resume reruns verify.
- `Resync` returns `(*Run, bool, error)` instead of the design's prose `Resync(ctx, run)` signature, so `ship` can tell whether the base moved and drive the one retry.
- The design does not cover an auto-closed run, whose worktree change folder is gone. The resync reads the design from the main tree and routes integration notes to the worktree run folder; the sync snapshot stays free of the change folder.
- `runview.finalState` and `dashboard.isActiveFinalStage` needed a `resync` case so a resumed resync does not read as an unstarted final gate.

## Open issues

- The retry checks the base twice before `replayForLanding` and the recipe. A base move during signing or the merge itself is not re-read, so `gitx.MergeBranch` could still create a merge commit instead of falling back.
- A resync verify command that writes files makes `Store.Materialize` refuse, because the worktree no longer matches the last checkpoint. The run stops resumable; a person must discard or commit the edit.
- Each resume of a stopped resync overwrites `verify-resync-a1.log`, because the single verify does not spend a gate attempt.

## Next-phase notes

- The ship report can read `Run.Sync` (`From`, `To`, `Folded`, `Resolved`), `Run.Checkpoints`, and `BranchHead` for the sync, commit count, and signature state.
- `printRunReport` still runs before `ship`; the next task moves it after so the one report shows the resync and the ship result.
- `Run.Gate.Checks` holds the resync verify rows, so the report can reuse it after a stopped or finished resync.

## Commit

Resync a finished run when its base moved

Ship syncs a done run onto its base branch before the recipe, so a run that finished on an older tip still lands a verified, linear branch. A stopped resync keeps its gate stage and resumes the sync or the verify.
