# Phase 2 Handoff: Post-Run Worktree Teardown, Commit Landing Flags, and Done Cleanup

## Done

- `runner.checkpointHandoff` now calls `r.materialize()` after updating the phase's last checkpoint, so
  `implement.commit = "unsigned"` / `"sign"` carries the final phase handoff and run log into the real commits.
- `runner.finish` removes the linked worktree for `implement.commit = "unsigned"` / `"sign"` after saving the finished
  run state. The branch already holds every task, so the worktree is only scratch space.
- `good-vibes commit` now has mutually exclusive `--merge` and `--checkout` flags. Replay runs against the project
  repository, and a finished run's worktree is removed before the branch moves.
- Commit refuses to remove a worktree whose tree differs from the last checkpoint, so manual edits are never discarded.
- `--merge` fast-forwards or merges the branch into the current checkout and prints `merged <branch> into <current>`.
  `--checkout` switches the main checkout to the branch and prints `checked out <branch>`.
- `good-vibes status` falls back to the latest done run when no run is active or stopped. It reads that run's worktree
  when the worktree still exists and has more ticked tasks than the main checkout, then prints
  `land: good-vibes commit <slug> --merge`.
- `good-vibes done` cleans up after closing: it removes any leftover run worktree, deletes `refs/good-vibes/<slug>/*`,
  and deletes the local run branch when it is merged into `HEAD` and not checked out.
- Integration tests cover `commit --merge`, `commit --checkout`, uncheckpointed worktree edits, status before landing,
  and `done` worktree/ref/branch cleanup.
- `docs/concepts/orchestrated-runs.md` and `docs/concepts/change-lifecycle.md` now describe the post-run worktree
  lifecycle, landing flags, and `done` cleanup.

## Deviations

- `done` skips all run cleanup when the project is not a git repository. `done` previously worked outside git, and its
  existing tests rely on that; the cleanup helpers need a repo, so the guard keeps the command usable there.
- If `Latest` fails for a reason other than `orchestrate.ErrNoRun`, `done` returns that error instead of silently using
  the fallback worktree path and branch. Only a missing run falls back, so corrupt run state is not hidden.
- The Phase 2 work also fixed the Phase 1 review blocker: `internal/config/config_test.go` now uses `assert.Empty`
  instead of `assert.Equal(t, "", ...)`, and `golangci-lint run` is clean.
- The two updated concept docs set `last_verified: 2026-11-03` because the stale check reported source changes on that
  date. The two docs no longer warn.

## Open issues

- With `implement.commit = "unsigned"` or `"sign"`, the worktree is deliberately removed at finish. `status` therefore
  cannot read branch progress and falls back to the main checkout's task count until the branch is landed with
  `commit --merge` or `--checkout`. This follows the design, but it is the one remaining path where status can show
  `0/N` after a finished run.
- `implement.commit = "none"` is accepted but not handled distinctly: checkpoints are still written and the worktree is
  kept, so it behaves like `checkpoint`. `docs/reference/config.md` still says it writes no refs and no commits. This is
  pre-existing and outside this change.
- `good-vibes check` still reports three stale-doc warnings (`implement-sessions.md`, `guides/herdr.md`,
  `guides/markdown.md`). They predate this change; the two docs this change touched no longer warn.
- Phase 1 reviewer nit remains: `RemoveWorktree("")` would resolve to the repo root because of `filepath.Join`. Every
  Phase 2 caller passes a non-empty worktree path, so it is not reachable today.
- `done` writes the ADR and deletes the change folder before cleanup. If cleanup fails, the command returns the error,
  but the change is already closed and only the leftover artifacts remain.

## Files touched

- `changes/worktree-lifecycle/design.md`
- `docs/concepts/change-lifecycle.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/cli/change_cmds.go`
- `internal/cli/cli_test.go`
- `internal/cli/commit.go`
- `internal/cli/commit_test.go`
- `internal/cli/done.go`
- `internal/cli/implement.go`
- `internal/config/config_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`

## Next-phase notes

- Phase 2 is the last phase in this design; there is no next phase to hand off to.
- Before closing, run `go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `good-vibes check`. The
  close-out should carry the `status` gap for `unsigned` / `sign` runs and the pre-existing `commit = "none"` mismatch.
- `commit --merge` and `--checkout` are covered from the CLI with a real linked worktree, so the tests exercise the same
  removal and replay path a person uses.

## Run log

- Mode: balanced
- Checkpoints: task-5, task-6, task-7, task-8, task-9, task-10
- Verify: passed
- Rounds used: 1 of 3
- Nits:
  - phase 1, task 2: in `internal/gitx/worktree.go:127` (`RemoveWorktree`), an empty `dir` argument resolves to `r.Dir`
    via `filepath.Join(r.Dir, "")`, running `git worktree remove` against the root repo. Add an early guard
    `if dir == "" { return errors.New("remove worktree needs a directory") }`.
  - phase 1 handoff: in `changes/worktree-lifecycle/handoffs/phase-1.md:47`, "Files touched" omits
    `changes/worktree-lifecycle/design.md`, which was modified to record Phase 1 progress and update risk notes.
  - phase 2, task 6: in `internal/cli/commit.go:165`, `removeWorktreeForReplay` returns `nil` when `run.Worktree` does
    not exist on disk (`errors.Is(err, os.ErrNotExist)`). Calling `repo.RemoveWorktree(run.Worktree)` instead would
    allow Git to prune stale worktree metadata if the directory was removed out of band.
  - phase 2, task 8: in `internal/cli/done.go:95`, `cleanupRun` checks `os.Stat(worktreeDir)` before calling
    `repo.RemoveWorktree(worktreeDir)`. `RemoveWorktree` already handles missing directories and runs
    `git worktree prune`. The `os.Stat` check is redundant and skips pruning stale worktree records when the directory
    is already gone. Call `repo.RemoveWorktree(worktreeDir)` directly.

## Reviewer check

- Reviewer 1 (agy@gemini-3.8-flash-medium): approved
