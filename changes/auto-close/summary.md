---
slug: auto-close
run: 20261120-192845-auto-close
outcome: done
generated: 2026-11-20T20:35:11Z
---

# Run summary: auto-close

## Outcome

- Status: done
- Branch: auto-close
- Close-out: written
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 58m44s
- Cost: $—
- Fresh input tokens: 1610973
- Cache read tokens: 17099692
- Cache write tokens: 0
- Output tokens: 148295

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 18858960 | $— |

## Phases

### Phase 1: Config, run state, and shared provenance

Tasks:

- [x] Add `implement.closeout.auto_close` (default `true`) to `internal/config/config.go`, `internal/config/defaults.toml`, and config tests, and add `CloseState` (`ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`), `Run.Close`, `CloseLine`, and `Checkpoint.Close` to `internal/orchestrate/state.go`.
- [x] Move the pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`) from `internal/cli/done.go` into `internal/change/provenance.go`, wire `internal/cli/done.go` to use them, and add unit tests in `internal/change` covering git-diff dirs, handoff fallback, and `Docs checked` related doc IDs.

Phase totals: 2 checkpoints, 10m3s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `implement.closeout.auto_close` (default `true`) to `internal/config/config.go`, `internal/config/defaults.toml`, and config tests, and add `CloseState` (`ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`), `Run.Close`, `CloseLine`, and `Checkpoint.Close` to `internal/orchestrate/state.go`.

- Added `AutoClose bool` (`toml:"auto_close"`) to `config.CloseoutConfig` in `internal/config/config.go` and set `auto_close = true` under `[implement.closeout]` in `internal/config/defaults.toml`.
- Added default, key-list, and override assertions for `implement.closeout.auto_close` in `internal/config/config_test.go`.
- Added `ClosePending`, `CloseDone`, `CloseSkipped`, `CloseFailed`, `CloseState`, `Run.Close`, `Checkpoint.Close`, and `CloseLine(run *Run)` to `internal/orchestrate/state.go`.
- Added `TestCloseStateRoundTrip` and `TestCloseLine` to `internal/orchestrate/state_test.go`.

### Task 2: Move the pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`) from `internal/cli/done.go` into `internal/change/provenance.go`, wire `internal/cli/done.go` to use them, and add unit tests in `internal/change` covering git-diff dirs, handoff fallback, and `Docs checked` related doc IDs.

- Moved pure ADR provenance helpers (`BuildDoneProvenance`, `HandoffFilesTouched`, and supporting path/bullet helpers) from `internal/cli/done.go` into `internal/change/provenance.go`.
- Wired `internal/cli/done.go` (`doneProvenance` and `gatherChangedPaths`) to call `change.BuildDoneProvenance` and `change.HandoffFilesTouched`.
- Added unit tests in `internal/change/provenance_test.go` covering git-diff directory collapsing, handoff `Files touched` fallback, and `Docs checked` related doc IDs.

### Phase 2: Auto-close step and commit replay

Tasks:

- [x] Implement `runner.autoClose` in `internal/orchestrate/autoclose.go` and invoke it from `runner.complete` after `writeRunSummary` (capturing `done/total` task counts before removing `changes/<slug>/`, refreshing existing docs indexes with the project directory's base name, rolling back to `preTree` on error, recording the `close` checkpoint, materializing real commits, and rewriting `.good-vibes/runs/<id>/summary.md`). Include unit tests for happy path, soft-skip/fail rollback, project-name index header, real-commit mode, and resume idempotency.
- [x] Teach `CommitPlans` (`internal/orchestrate/commit.go`) and `summary.go` to handle `Checkpoint.Close` (separate final commit under `PerTask` and `PerPhase` with `Change`/`ADR`/`Ticket` trailers, folded into `PerSquash`, excluded from phase checkpoint counts) with unit tests verifying pre-close trees retain `proposal.md` and `design.md`.

Phase totals: 2 checkpoints, 36m49s, $—, 12279432 input / 86978 output / 11668608 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Implement `runner.autoClose` in `internal/orchestrate/autoclose.go` and invoke it from `runner.complete` after `writeRunSummary` (capturing `done/total` task counts before removing `changes/<slug>/`, refreshing existing docs indexes with the project directory's base name, rolling back to `preTree` on error, recording the `close` checkpoint, materializing real commits, and rewriting `.good-vibes/runs/<id>/summary.md`). Include unit tests for happy path, soft-skip/fail rollback, project-name index header, real-commit mode, and resume idempotency.

- Implemented `runner.autoClose` in `internal/orchestrate/autoclose.go` and initialized `Run.Close` (`ClosePending`) in `resolveCloseout` when both `closeout.enabled` and `closeout.auto_close` are true.
- Wired `runner.complete` in `internal/orchestrate/run.go` to capture `done/total` task counts before calling `autoClose` and pass them to `finish(done, total)`, and skipped change-folder validation in `setup`/`loop`/`complete` when resuming an already `CloseDone` run.
- Added `CloseLine` rendering and `rewriteRunFolderSummary` in `internal/orchestrate/summary.go` so `.good-vibes/runs/<id>/summary.md` reflects the final close status even after `changes/<slug>/` is deleted.
- Added `internal/orchestrate/autoclose_test.go` covering happy path, project-name docs index header, soft-skip/fail/index-error rollback, real-commit mode, and resume idempotency; updated existing `closeout_test.go` assertions that inspect `changes/<slug>/` post-run to set `AutoClose = false`.

### Task 4: Teach `CommitPlans` (`internal/orchestrate/commit.go`) and `summary.go` to handle `Checkpoint.Close` (separate final commit under `PerTask` and `PerPhase` with `Change`/`ADR`/`Ticket` trailers, folded into `PerSquash`, excluded from phase checkpoint counts) with unit tests verifying pre-close trees retain `proposal.md` and `design.md`.

- Added `closeCommitMessage` and `closeADRPath` in `internal/orchestrate/commit.go` and updated `taskPlans`, `phasePlans`, and `squashPlans` to handle `Checkpoint.Close` (separate final commit with `Change`/`ADR`/`Ticket` trailers and no `Phase` trailer under `PerTask` and `PerPhase`; folded into the single commit with a `- Close: wrote <ADRPath> and removed changes/<slug>/` bullet under `PerSquash`).
- Updated `checkpointsForPhase` in `internal/orchestrate/summary.go` to skip `Checkpoint.Close` so phase checkpoint counts and checkpoint lists exclude the post-run close checkpoint.
- Added unit tests in `internal/orchestrate/commit_test.go` (`TestCommitPlansCloseCheckpoint`, `TestCommitPlansAutoClosePreCloseTreesRetainChangeFiles`) verifying commit messages, trailers, and that pre-close trees retain `proposal.md` and `design.md` while the close tree contains the ADR and removes `changes/<slug>/`.
- Added `TestBuildSummaryExcludesCloseCheckpointFromPhaseCounts` in `internal/orchestrate/summary_test.go`.

### Phase 3: Landing cleanup, status, and docs

Tasks:

- [x] Extend `gitx.Repo.InspectLanding` (`internal/gitx/land.go`) and `internal/cli/land.go` for auto-closed runs: classify untracked/dirty main-tree files under `changes/<slug>/` against `run.ChangeCopy` (moving safe copies to `main-backup/` and pruning empty folders while preserving `StaleChange` recovery), print `closed: <ADRPath>` instead of `next: good-vibes done <slug>`, run `cleanupRun` after merge/checkout, and render `CloseLine` in `good-vibes status <slug>`. Add `gitx` and end-to-end CLI landing tests.
- [x] Docs: update `ARCHITECTURE.md` (Overview diagram and Invariants lifecycle to show orchestrated runs closing into an ADR inside the run worktree before landing), `docs/concepts/orchestrated-runs.md`, `docs/concepts/change-lifecycle.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

Phase totals: 3 checkpoints, 11m5s, $—, 5115192 input / 48636 output / 4481394 cache read / 0 cache write tokens

Checkpoints: task-5, task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Extend `gitx.Repo.InspectLanding` (`internal/gitx/land.go`) and `internal/cli/land.go` for auto-closed runs: classify untracked/dirty main-tree files under `changes/<slug>/` against `run.ChangeCopy` (moving safe copies to `main-backup/` and pruning empty folders while preserving `StaleChange` recovery), print `closed: <ADRPath>` instead of `next: good-vibes done <slug>`, run `cleanupRun` after merge/checkout, and render `CloseLine` in `good-vibes status <slug>`. Add `gitx` and end-to-end CLI landing tests.

- Extended `gitx.Repo.InspectLanding` (`internal/gitx/land.go`) with `cleanChange bool` so dirty/untracked main-tree files under `changes/<slug>/` are classified against `run.ChangeCopy` even when neither `HEAD` nor the run branch contains `changes/<slug>/`, preserving `StaleChange` recovery for hand-edited files while marking clean copies as `SafeBackups`.
- Updated `internal/cli/land.go` and `internal/cli/commit.go` for auto-closed runs: prune empty `changes/<slug>/` directories after moving backups to `main-backup/`, print `closed: <ADRPath>` instead of `next: good-vibes done <slug>`, and run `cleanupRun` after merge or checkout (leaving checkpoint refs intact on `keep`).
- Updated `internal/cli/change_cmds.go` to render `orchestrate.CloseLine(run)` in `good-vibes status <slug>` and keep `Done` auto-closed runs visible in `currentRun`.
- Added `gitx` (`TestInspectLandingCleanChangeClassifiesUntrackedChangeFiles`) and CLI (`TestApplyLandAutoClosedMergesAndCleansUp`, `TestApplyLandAutoClosedCheckoutCleansUpRefs`, `TestApplyLandScreenAutoClosedStaleChangeAndKeep`, `TestStatusShowsCloseState`) tests.

### Task 6: Docs: update `ARCHITECTURE.md` (Overview diagram and Invariants lifecycle to show orchestrated runs closing into an ADR inside the run worktree before landing), `docs/concepts/orchestrated-runs.md`, `docs/concepts/change-lifecycle.md`, and `docs/reference/config.md`, then run `good-vibes docs generate` and verify `good-vibes docs lint`, `docs names`, and `docs fences`.

- Updated `ARCHITECTURE.md` (Overview flowchart, Invariants state diagram, and Code map prose line count) to show orchestrated runs auto-closing into an ADR inside the run worktree before landing.
- Updated `docs/concepts/change-lifecycle.md` (Statuses and Steps) to cover `auto_close`, `status` close state reporting, and when `good-vibes done` still applies.
- Updated `docs/concepts/orchestrated-runs.md` to document the `close` checkpoint, auto-close step and soft-failure rollback, `Close:` summary line, `closed: <ADRPath>` landing output, ref/branch cleanup, and main-tree `ChangeCopy` / `StaleChange` protection for auto-closed runs.
- Updated `docs/reference/config.md` (`implement.closeout.auto_close` in the Close-out section) and ran `good-vibes docs generate` to refresh the generated config keys table.
- Verified `docs generate --check`, `docs lint` (0 errors, 2 pre-existing `covers-overlap` warnings), `docs names`, and `docs fences` all pass.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Docs checked

- docs/reference/commands.md — updated
