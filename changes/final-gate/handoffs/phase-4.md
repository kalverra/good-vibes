# Phase 4: Landing

## Done

- Added `Run.ChangeCopy`, filled at setup with the blob hash of every change-folder file copied from the main tree.
  Hashing uses `git hash-object`; keys are repo-relative paths, with symlinks resolved on both sides so macOS temp paths
  compare correctly.
- Added `gitx.Repo.LandBlockers`: it lists main-tree files the merge would overwrite, comparing the branch against its
  merge base so files only the main checkout changed are not false blockers. Each blocker carries its working-tree hash
  and whether it is untracked.
- Added the landing backup move. A blocking file that matches `Run.ChangeCopy` or the branch's blob is moved to
  `.good-vibes/runs/<id>/main-backup/` before the merge. Any mismatch stops the merge before it starts and names the
  files, so a person's edits are never lost.
- Made `MergeBranch` return the conflicted paths and run `git merge --abort` after a conflicted merge, so the main tree
  is never left half merged.
- Moved merge and checkout into one `cli.land` helper. `commit --merge` and `commit --checkout` both use it, and a
  staging/landing test hook reuses the existing CLI harness fixture.
- Added `implement.final.land` with `ask`, `merge`, `checkout`, and `none`; default is `ask`. Plain config, profiles,
  defaults, and validation all cover it, and `RunSettings.Land` saves the choice for resumes.
- Applied landing after an approved `implement` run. `merge` and `checkout` land directly, `ask` prompts on a terminal
  with `[m]erge / [c]heckout / [l]ater`, and `none` or a non-terminal `ask` prints the `commit` command. A stopped run
  is never landed.
- Checkpoint runs replay their checkpoints before landing. Runs under `implement.commit = "unsigned"` or `"sign"`, and
  runs whose worktree is gone, skip the replay and only land the existing branch.
- Added the landing choice to `implement --print`.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/config.md` with landing behavior, the backup move,
  real-commit replay skip, stopped runs, and the config surface.
- Added tests for matching and hand-edited untracked change folders, conflicting main branches, diverged-main blocker
  filtering, staged-add restoration, config defaults and profile overrides, saved landing choices, merge landing,
  stopped runs, non-terminal `ask`, replay skipping for real commits, and prompt parsing.

## Deviations

- `LandBlockers` diffs `HEAD...branch` (merge base to branch), not `HEAD..branch`. The two-dot form listed files only
  the main checkout changed and refused merges that would have been clean. The design's wording already meant "files the
  branch changes"; the implementation now does that.
- A staged new file is treated as a matching copy even though it is not untracked. `RestorePath` removes it from the
  index with `git rm --cached` instead of checking out a HEAD version that does not exist. The file itself is already in
  the backup.
- The landing helpers take the project directory explicitly (`land`, `replayForLanding`, `landDoneRun`) rather than
  relying on the command's working directory.
- `implement --print` prints `land <mode>`. `status` keeps its existing `land: good-vibes commit <slug> --merge` line
  for a done run; it does not add a second mode line.
- The external CLI tests reach the internal landing helpers through a small `export_test.go` hook so they can reuse the
  existing `checkpointedRun` fixture and harness git helper.

## Open issues

- `status` does not print the configured landing mode for a stopped run; it only prints the commit command for a done
  run.
- `replayForLanding` decides real-commit versus checkpoint replay from the current config and whether the worktree still
  exists. A run started under `checkpoint` but resumed after config changed to `unsigned` could skip the replay while
  its old worktree remains. Changing commit mode mid-run is not a normal path.
- Checkout does not run the backup move, only merge does. Choosing checkout while the main tree has an untracked
  matching change folder can still fail the checkout. The design scopes the backup move to merge.
- Auto landing removes the worktree through replay, so the phase 3 limitation remains: after landing, `status` may not
  find the finished run through `changeForRun`, even though its summary remains in the change folder.

## Files touched

- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/land.go`
- `internal/gitx/land_test.go`
- `internal/gitx/commit.go`
- `internal/gitx/commit_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/cli/export_test.go`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`

## Next-phase notes

- This is the last phase. The close-out can use `summary.md` for run facts and this handoff for the landing behavior.
- Landing is one flow after `orchestrate.Start`: close the dashboard, print the summary, then apply `final.land`.
- The backup path for a matching main-tree copy is `.good-vibes/runs/<id>/main-backup/`; preserve it in any close-out
  notes.
- `good-vibes commit` remains the manual path and shares the same `land` helper and blocker protections.

## Run log

- Mode:
- Checkpoints: task-9, task-10, phase-4-review-2
- Verify: passed
- Rounds used: 2 of 2
- Nits:
  - phase 1 review: internal/orchestrate/run.go:833-838 — `beginFinalGate()` already calls `r.save()` when it creates
    the gate, so the `r.save()` immediately after it in `loop` is a redundant write of the same state. Drop it, or move
    the save out of `beginFinalGate` so each call site owns its persistence (one idiom for one job).
  - phase 1 review: internal/orchestrate/commit.go `taskPlans` — the phase commit message is built for every checkpoint
    and then discarded when `checkpoint.Final` is set. An if/else on `checkpoint.Final` (guard clause) would put the
    special case first and skip the wasted `Sprintf`.
  - phase 2 review: internal/cli/implement.go:319 (chooseStart) still seeds `PickOptions.Final` with `initial.Final` on
    new runs, but `initFinal`/`changeStyle` now ignore `opts.final` unless resuming, so the value is dead on the new-run
    path. Harmless (it equals `styles[style].Final`), but dropping it or a one-line comment on `PickOptions.Final`
    saying it is the resume seed would save the next reader a trace.
  - phase 3 review: internal/change/handoff.go — `HandoffSection`'s comment says it returns "one level-two section", but
    `markdown.SectionBody` matches the first heading with that text at any level. A handoff with a `#### Done`
    subsection before `## Done` would copy the wrong body. Fix the comment, or assert the level in the lookup.
  - phase 3 review: internal/cli/change_cmds.go — when no summary file exists and the run has a gate, `printStatus`
    forces `ok = true` and prints `plannedSummaryPath`, so `status` shows a `summary:` line for a file that does not
    exist. For a run still inside the gate it points at the change folder, but a stop in the gate writes the summary to
    the run folder, so the shown path can be wrong. Consider printing the planned path only once it exists, or labeling
    it as planned.
