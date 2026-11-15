# Phase 1: Phase 1: Move the run temp folder out of the module root

## Done

### Task 1: Add `gitx.WorktreeTemp`, build the profile's temp variables and git ceiling from it, create it in `EnsureEnvProfile`, and drop `orchestrate.RunTempDir`. Update the tests and the `verify` fixtures that name the old path, add the end-to-end test that two gate runs over a temp-file test report `(cached)`, and update the run environment paragraphs in `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md`.

- `gitx.WorktreeTemp(worktree)` returns the worktree's `.tmp` sibling, and `orchestrate.RunTempDir` is gone.
  `BuildEnvProfile` points `TMPDIR`, `TMP`, `TEMP`, and `GOTMPDIR` at that sibling and still appends it last in
  `GIT_CEILING_DIRECTORIES`; `EnsureEnvProfile` creates the sibling with `fsx.MkdirAll`.
- The profile, lane, and CLI tests compare against `gitx.WorktreeTemp` instead of `.good-vibes/tmp` under the worktree.
  `TestBuildEnvProfileIsPerWorktree` pins the sibling layout, and `TestEnsureEnvProfileKeepsSavedAndCreatesTemp` checks
  the folder is created outside the worktree.
- The `checks`, `agent_verify`, and `cli verify` fixtures write their markers through `"$TMPDIR/..."` and read them from
  `gitx.WorktreeTemp`, so they no longer create the old in-tree folder.
- `TestGoTestCacheHitsWithSiblingTemp` builds a throwaway Go module whose test writes under `t.TempDir()`, runs
  `go test ./...` twice through `CommandEnv(EnsureEnvProfile(...))`, and requires `(cached)` on the second run. It
  skips under `-short` and when `go` is not on `PATH`.
- `docs/reference/config.md` and `docs/concepts/orchestrated-runs.md` describe the sibling temp folder and why Go's test
  cache now reuses packages that write temp files.

### Task 2: Remove the sibling temp folder in `Repo.RemoveWorktree`, with tests for a missing folder, a lane worktree, and a neighbouring folder left alone.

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

### Task 1

- The design's verification says "through `CommandEnv(BuildEnvProfile(...))`". `BuildEnvProfile` does not create the
  folder; `EnsureEnvProfile` does, so the cache test uses `EnsureEnvProfile` and then `CommandEnv` with no extra pins.
- The cache test pins `GOFLAGS=""` in the profile. Without it, a caller's inherited `GOFLAGS=-count=1` would make the
  second run fresh and fail the test, which is not what the test measures.

### Task 2

- None.

## Open issues

### Task 1

- Task 2 has not landed: nothing removes the sibling folder yet. Every test project lives under `t.TempDir()`, so the
  leftovers disappear with it, but a hand-run of the tool leaves `.tmp` folders beside lane and run worktrees until
  `Repo.RemoveWorktree` learns to remove them.
- The docs say the temp folder is a sibling but do not yet tell a sandboxed harness how to pin `TMPDIR` back to a
  writable folder. That guidance belongs to phase 2's `env` documentation.

### Task 2

- None. If `git worktree remove` fails, the temp folder stays so a retry keeps its cache; the worktree and folder still
  leave together whenever removal succeeds.

## Next-phase notes

### Task 1

- `Repo.RemoveWorktree` normalizes a relative `dir` against `r.Dir` before checking it. Call `WorktreeTemp` only after
  that normalization, or a relative input will name the wrong sibling.
- `RemoveWorktree` runs from `done`, `commit`, lane cleanup, and `Worktree.Remove`; removing the sibling there covers all
  of them. `os.RemoveAll` on a missing folder returns nil, which matches the design's "missing is fine".
- Lane worktrees are `<worktree>-p<n>`, so their sibling is `<worktree>-p<n>.tmp`; a test should leave a neighbouring
  `other.tmp` alone to prove the path is exact.

### Task 2

- Phase 2's `GOFLAGS = "-count=1"` pin and sandbox `TMPDIR` guidance are independent of removal; the profile and cache
  behavior from task 1 is unchanged.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/cli/verify_test.go`
- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`
- `internal/orchestrate/agent_verify_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/env.go`
- `internal/orchestrate/env_cache_test.go`
- `internal/orchestrate/env_internal_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 11s, test 1m13.3s, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
