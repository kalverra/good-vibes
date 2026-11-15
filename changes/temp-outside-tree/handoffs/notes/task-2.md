# Task 2 handoff

## Done

- `Repo.RemoveWorktree` removes `gitx.WorktreeTemp(dir)` after `git worktree prune`, so `done`, `commit`, lane cleanup,
  and `Worktree.Remove` all clear the sibling folder. A missing folder is not an error, and the temp path is built after
  a relative `dir` is resolved against the repo root.
- `TestRemoveWorktreeRemovesTempFolder` removes a populated folder and leaves a neighbouring `other.tmp` alone.
  `TestRemoveWorktreeMissingTempFolderIsNotAnError` covers a worktree that never wrote temp files.
- `TestRemoveWorktreeMissingDirPrunesMetadata` now proves a hand-deleted worktree still loses its temp folder, and
  `TestRemoveWorktreeAcceptsRelativePath` proves a relative path names the same folder.
- `TestRemoveLaneWorktrees` creates temp folders for the run, both lanes, and a non-lane preview worktree; only the lane
  folders go.
- `docs/concepts/orchestrated-runs.md` says the temp folder is removed with its worktree.

## Deviations

- None.

## Open issues

- None. If `git worktree remove` fails, the temp folder stays so a retry keeps its cache; the worktree and folder still
  leave together whenever removal succeeds.

## Next-phase notes

- Phase 2's `GOFLAGS = "-count=1"` pin and sandbox `TMPDIR` guidance are independent of removal; the profile and cache
  behavior from task 1 is unchanged.
