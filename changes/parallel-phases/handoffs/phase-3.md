# Phase 3 handoff: Git merge and lane worktrees

## Done

- Added `Repo.MergeTrees(base, ours, theirs)` in `internal/gitx/merge.go`. It runs
  `git merge-tree --write-tree --name-only -z --no-messages --merge-base=<base>` and returns
  `MergeResult{Tree, Conflicts}`.
- `MergeTrees` writes only git objects. It never touches a worktree, index, or branch, so lanes can keep working while
  it runs. A conflict is returned as data: `Conflicts` lists repo-relative paths and `Tree` is the conflicted tree with
  conflict markers. An error means git could not merge at all. Both commits and trees are accepted as revisions.
- `-z --name-only` keeps each conflicted path in its own NUL-separated field, so spaces and other characters in paths
  survive. `--no-messages` keeps the prose message section out of the conflict list.
- Added `internal/gitx/version.go` with `MinGitVersion` (2.40.0), `ErrGitTooOld`, `GitVersion()`,
  `RequireGitVersion(have)`, and `CheckMergeTreeSupport()`. The parser accepts bare versions, `git version` output, and
  vendor suffixes such as `2.43.0.windows.1`.
- Clarified `EnsureWorktree`'s contract: a new branch starts at `base` (the group checkpoint for a lane), an empty base
  means `HEAD`, and an existing branch is left where it is so a lane can resume.
- Added `Repo.RemoveLaneWorktrees(worktreeDir, branch)` in `internal/gitx/worktree.go`. It removes lane worktrees
  `<worktreeDir>-p<n>` and lane branches `<branch>-p<n>`, including branches that outlived their worktrees. It is
  idempotent and leaves non-lane siblings such as `<worktreeDir>-preview` alone.

## Deviations

- `EnsureWorktree` already created a new branch at its `base` argument. This phase changed no behavior there; it
  documented the reason and added a test that proves a lane branch starts at a base commit that is not `HEAD`.
- `RemoveLaneWorktrees` takes the run worktree path and run branch rather than a bare slug. The branch name comes from
  config (`change.branch_prefix` plus the slug), so the caller has the real value; gitx keeps no knowledge of
  `.good-vibes/worktrees` or branch prefixes.
- `RequireGitVersion` takes the version string as an argument instead of reading git itself, so an old version is
  testable without installing one. `CheckMergeTreeSupport` is the convenience that reads the binary and compares.

## Open issues

- Phase 4 should call `repo.CheckMergeTreeSupport()` once when a group starts. An error wrapping `gitx.ErrGitTooOld`
  should stop the run with its message before any lane starts.
- Phase 4 detects a merge conflict with `len(result.Conflicts) > 0`, not with an error. The result's `Tree` is a tree
  object; apply it with `Worktree.ResetToTree`.
- `EnsureWorktree` reuses an existing branch as-is and does not reset it to `base`. That is what resume needs, but a
  fresh group must either remove stale `<slug>-p<n>` lanes first or be sure their branches are gone. Use
  `RemoveLaneWorktrees` before starting a group from scratch.
- `RemoveLaneWorktrees` matches a worktree only when both its folder and its branch use the same `<branch>-p<n>` /
  `<worktreeDir>-p<n>` name. It does not delete lane checkpoint refs under `refs/good-vibes/<slug>/p<n>/`; the existing
  `done` cleanup of `refs/good-vibes/<slug>/` covers those in phase 6.
- `MergeTrees` shells out with the package's 30-second timeout, like every other git call.

## Files touched

- `internal/gitx/merge.go` (new)
- `internal/gitx/merge_test.go` (new)
- `internal/gitx/version.go` (new)
- `internal/gitx/version_test.go` (new)
- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`

## Next-phase notes

- Phase 4's landing step can use `MergeTrees(Group.Base, runTree, laneTree)` directly. It needs no checkout and leaves
  the run worktree untouched until `ResetToTree` applies the result.
- `EnsureWorktree(dir, branch, Group.Base)` already creates a lane branch at the group's checkpoint. Phase 4 only needs
  to choose the path and branch names from the run record and slug.
- Phase 6's `done` cleanup can call `RemoveLaneWorktrees(run.Worktree, run.Branch)` before it removes the run worktree.
- Tests run: `go test ./internal/gitx/`, `go test -race ./internal/gitx/`, `go vet ./internal/gitx/`, and
  `golangci-lint run ./internal/gitx/...` (0 issues).

## Run log

- Mode:
- Checkpoints: task-6, task-7, task-8
- Verify: passed
- Rounds used: 1 of 2
