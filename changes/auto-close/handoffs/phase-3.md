# Phase 3: Phase 3: Landing cleanup, status, and docs

## Done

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

## Deviations

### Task 5

- Updated `currentRun` in `internal/cli/change_cmds.go` to retain `Done` runs with `CloseDone`, because auto-close deletes `changes/<slug>/` from the run worktree so `view.InRun` is `false` even before landing.

### Task 6

- Trimmed one prose line in the `Code map` section of `ARCHITECTURE.md` to clear a pre-existing `prose` warning that became an error once `ARCHITECTURE.md` was modified.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `ARCHITECTURE.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/gitx/land.go`
- `internal/gitx/land_test.go`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: docs 1.7s; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
