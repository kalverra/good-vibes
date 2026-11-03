---
slug: worktree-lifecycle
---

# Worktree Lifecycle and Post-Run Landing

## Context

Orchestrated runs (`internal/orchestrate/run.go`) create a linked Git worktree at `.good-vibes/worktrees/<slug>` on
branch `<change.branch_prefix><slug>` (currently defaulting to `gv/<slug>` in `internal/config/defaults.toml`). During
the run:

- `runner.setup` copies `changes/<slug>/` from the main checkout into the worktree so uncommitted proposals and designs
  travel into the run.
- `Worktree.Snapshot` (`internal/gitx/worktree.go`) stages the worktree and writes a commit object under
  `refs/good-vibes/<slug>/task-<n>` without moving the worktree's `HEAD`.
- `runner.checkpointHandoff` updates the last checkpoint of a phase with `handoffs/phase-<n>.md` and any design
  adjustments, but does not call `runner.materialize()`, so `implement.commit = "unsigned"` or `"sign"` misses the final
  phase handoff on the branch unless `good-vibes commit` is run afterward.
- `Repo.Replay` (`internal/gitx/commit.go`) rebuilds commits from `run.Base` and runs
  `git update-ref refs/heads/<branch> <head>`. Because the branch is still checked out in
  `.good-vibes/worktrees/<slug>`, moving the branch ref out from under the linked worktree leaves the worktree's index
  and working tree out of sync with its `HEAD`.
- `Worktree.Remove` (`internal/gitx/worktree.go:110`) is implemented and unit-tested, but has zero callers outside
  `worktree_test.go`.
- `command.changeForRun` (`internal/cli/implement.go:812`) only inspects
  `orchestrate.NewStore(dir).Unfinished(ch.Slug)`. As soon as a run reaches `orchestrate.Done`, `Unfinished` returns
  `false` and `good-vibes status` reverts to reading the main checkout's unticked `changes/<slug>/design.md`.

## Approach

### 1. Drop the default `gv/` branch prefix

Change `change.branch_prefix` in `internal/config/defaults.toml` from `"gv/"` to `""`. A run for `rate-limit-api` now
creates branch `rate-limit-api` by default. Keep `change.branch_prefix` in `ChangeConfig` so projects that want a prefix
can still set one in `good-vibes.toml` or user config.

### 2. Git helpers for worktree teardown, branch landing, and ref cleanup (`internal/gitx`)

Add focused methods on `gitx.Repo`:

```go
// RemoveWorktree forces removal of a linked worktree directory and prunes
// stale worktree metadata. A missing directory is not an error.
func (r *Repo) RemoveWorktree(dir string) error

// DeleteRefsWithPrefix deletes every ref under prefix (for example
// "refs/good-vibes/rate-limit-api/").
func (r *Repo) DeleteRefsWithPrefix(prefix string) (int, error)

// MergeBranch merges branch into the current checkout, preferring --ff-only
// and falling back to --no-edit when histories have diverged.
func (r *Repo) MergeBranch(branch string) error

// Checkout switches the repository's working tree to branch.
func (r *Repo) Checkout(branch string) error

// DeleteMergedBranch deletes branch with `git branch -d` when it exists, is not
// the current branch, and is an ancestor of HEAD. It reports whether the branch
// was deleted.
func (r *Repo) DeleteMergedBranch(branch string) (bool, error)
```

Refactor `Worktree.Remove` to delegate worktree removal and pruning to `r.RemoveWorktree(w.Dir)` so both paths share one
implementation.

### 3. Materialize handoffs and remove finished worktrees on commit (`internal/orchestrate` and `internal/cli/commit.go`)

- In `runner.checkpointHandoff` (`internal/orchestrate/run.go`), call `r.materialize()` after updating the phase's last
  checkpoint so `implement.commit = "unsigned"` and `"sign"` include the phase handoff and run log on the branch.
- In `runner.finish` (`internal/orchestrate/run.go`), when `implement.commit` is `"unsigned"` or `"sign"` and
  `r.worktree != nil`, remove the linked worktree via `r.worktree.Remove(false)` after saving the finished run state.
  All work is already on `r.run.Branch` and `refs/good-vibes/<slug>/*`.
- In `command.commitCmd` / `command.replayRun` (`internal/cli/commit.go`):
  - Add `--merge` and `--checkout` boolean flags to `good-vibes commit <slug>` (mutually exclusive via
    `cmd.MarkFlagsMutuallyExclusive("merge", "checkout")`).
  - Run `Repo.Replay` against the project repository `gitx.New(dir)`.
  - When `run.Status == orchestrate.Done` (or when `--merge` or `--checkout` is requested) and `run.Worktree` exists,
    remove the linked worktree via `repo.RemoveWorktree(run.Worktree)` before updating the branch ref so the worktree
    never becomes desynchronized and the branch is unlocked.
  - If `--merge` is set, call `repo.MergeBranch(run.Branch)` in `dir` and print `merged <branch> into <current>`.
  - If `--checkout` is set, call `repo.Checkout(run.Branch)` in `dir` and print `checked out <branch>`.

### 4. Keep `status` reading the finished worktree until landed (`internal/cli`)

Update `command.changeForRun` (`internal/cli/implement.go`) and `command.printStatus` (`internal/cli/change_cmds.go`):

- If `Unfinished(ch.Slug)` returns no active/stopped run, check `Latest(ch.Slug)`.
- When the latest run has `run.Status == orchestrate.Done` and `run.Worktree` still exists on disk, load the worktree's
  `*change.Change`. If the worktree copy has more completed tasks than the main tree copy, return `(inRun, run)` so
  `good-vibes status` displays the completed task count (`N/N`) instead of `0/N`, and prints
  `land: good-vibes commit <slug> --merge` in `good-vibes status <slug>`.

### 5. Clean up worktree, checkpoint refs, and merged branch in `good-vibes done` (`internal/cli/done.go`)

After `c.store(loaded, dir).Done(...)` writes the ADR and deletes `changes/<slug>/`:

1. Look up the latest run (`orchestrate.NewStore(dir).Latest(slug)`) to find `run.Worktree` and `run.Branch` (falling
   back to `.good-vibes/worktrees/<slug>` and `loaded.Config.Change.BranchPrefix + slug`).
2. If the worktree directory exists on disk, remove it with `repo.RemoveWorktree(worktreeDir)`.
3. Delete hidden checkpoint refs with `repo.DeleteRefsWithPrefix("refs/good-vibes/" + slug + "/")`.
4. Call `repo.DeleteMergedBranch(branch)` to remove the local change branch if it has been merged into `HEAD` and is not
   currently checked out.

## Verification

- `go test ./...` and `golangci-lint run` pass.
- Config test verifies `change.branch_prefix` defaults to `""` and can still be overridden to `"gv/"`.
- End-to-end CLI test for `commit`:
  - After a completed run with `implement.commit = "checkpoint"`, `good-vibes status <slug>` still reports `N/N` tasks
    while the worktree exists.
  - `good-vibes commit <slug> --merge` replays the checkpoints onto `<slug>`, removes `.good-vibes/worktrees/<slug>`,
    and fast-forwards the main checkout so `changes/<slug>/design.md` has all tasks ticked and `handoffs/` is present in
    the main tree.
  - `good-vibes commit <slug> --checkout` replays the checkpoints, removes `.good-vibes/worktrees/<slug>`, and checks
    out `<slug>` in the main workspace.
- End-to-end CLI test for `done`:
  - `good-vibes done <slug>` removes any leftover `.good-vibes/worktrees/<slug>`, deletes `refs/good-vibes/<slug>/*`,
    and deletes the merged `<slug>` branch when run from `main`.
- `good-vibes docs lint`, `good-vibes docs index`, and `good-vibes check` pass.

## Risks

- **Removing a worktree with uncheckpointed manual edits:** If a person manually edits files inside
  `.good-vibes/worktrees/<slug>` after a run finishes and then runs `good-vibes commit <slug>`, `RemoveWorktree` would
  discard those manual edits. Mitigation: before removing an existing worktree in `replayRun`, compare `worktree.Tree()`
  against the last checkpoint's `Tree`; if they differ, refuse to remove the worktree and return a clear error telling
  the user about the uncommitted worktree changes.
- **Branch name collisions when `branch_prefix` is empty:** A slug like `main` or an existing tag/branch name could
  collide with an existing branch. Mitigation: `EnsureWorktree` already checks whether the branch is checked out in
  another worktree (`branch %q is already checked out at %s`), and `change.branch_prefix` remains configurable for repos
  that want a namespace.
- **Existing tests expecting `gv/<slug>`:** Most `internal/cli`, `internal/gitx`, `internal/orchestrate`, and
  `internal/watch` fixtures set an explicit branch name, so they keep working after the default changes. Phase 1 updated
  the default assertion in `internal/config` and the CLI fixtures that mirrored the old default.

## TODO

### Phase 1: Default Branch Prefix and Git Worktree Lifecycle Helpers

- [x] Change `change.branch_prefix` from `"gv/"` to `""` in `internal/config/defaults.toml` and update default-prefix
      assertions in `internal/config/config_test.go`, `internal/cli/cli_test.go`, and `internal/cli/implement_test.go`
- [x] Add `RemoveWorktree`, `DeleteRefsWithPrefix`, `MergeBranch`, `Checkout`, and `DeleteMergedBranch` to
      `internal/gitx/worktree.go` and `internal/gitx/commit.go`, and refactor `Worktree.Remove` to use `RemoveWorktree`
- [x] Add unit tests in `internal/gitx/worktree_test.go` and `internal/gitx/commit_test.go` covering `RemoveWorktree`,
      `DeleteRefsWithPrefix`, `MergeBranch`, `Checkout`, and `DeleteMergedBranch`
- [x] Docs: update `docs/reference/config.md` and `README.md` for the empty default `change.branch_prefix`

### Phase 2: Post-Run Worktree Teardown, Commit Landing Flags, and Done Cleanup

- [x] Call `r.materialize()` at the end of `runner.checkpointHandoff` and remove the worktree in `runner.finish` when
      `implement.commit` is `"unsigned"` or `"sign"` in `internal/orchestrate/run.go`
- [x] Update `command.commitCmd` and `command.replayRun` in `internal/cli/commit.go` to support `--merge` and
      `--checkout`, verify no uncheckpointed edits exist in the worktree, and remove the finished run worktree when
      replaying checkpoints
- [x] Update `command.changeForRun` in `internal/cli/implement.go` and `command.printStatus` in
      `internal/cli/change_cmds.go` so `good-vibes status` reads a finished run's worktree until its tasks are landed in
      the main checkout
- [x] Update `command.doneCmd` in `internal/cli/done.go` to remove any leftover run worktree, delete
      `refs/good-vibes/<slug>/*` refs, and delete the local run branch when it is merged into `HEAD`
- [x] Add integration tests in `internal/cli/commit_test.go` and `internal/cli/cli_test.go` covering `commit --merge`,
      `commit --checkout`, `status` after a finished run before landing, and worktree/ref/branch cleanup on `done`
- [x] Docs: update `docs/concepts/orchestrated-runs.md` and `docs/concepts/change-lifecycle.md` to document the post-run
      worktree lifecycle, `commit --merge` / `--checkout`, and `done` cleanup
