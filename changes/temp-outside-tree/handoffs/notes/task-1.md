# Task 1 handoff

## Done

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

## Deviations

- The design's verification says "through `CommandEnv(BuildEnvProfile(...))`". `BuildEnvProfile` does not create the
  folder; `EnsureEnvProfile` does, so the cache test uses `EnsureEnvProfile` and then `CommandEnv` with no extra pins.
- The cache test pins `GOFLAGS=""` in the profile. Without it, a caller's inherited `GOFLAGS=-count=1` would make the
  second run fresh and fail the test, which is not what the test measures.

## Open issues

- Task 2 has not landed: nothing removes the sibling folder yet. Every test project lives under `t.TempDir()`, so the
  leftovers disappear with it, but a hand-run of the tool leaves `.tmp` folders beside lane and run worktrees until
  `Repo.RemoveWorktree` learns to remove them.
- The docs say the temp folder is a sibling but do not yet tell a sandboxed harness how to pin `TMPDIR` back to a
  writable folder. That guidance belongs to phase 2's `env` documentation.

## Next-phase notes

- `Repo.RemoveWorktree` normalizes a relative `dir` against `r.Dir` before checking it. Call `WorktreeTemp` only after
  that normalization, or a relative input will name the wrong sibling.
- `RemoveWorktree` runs from `done`, `commit`, lane cleanup, and `Worktree.Remove`; removing the sibling there covers all
  of them. `os.RemoveAll` on a missing folder returns nil, which matches the design's "missing is fine".
- Lane worktrees are `<worktree>-p<n>`, so their sibling is `<worktree>-p<n>.tmp`; a test should leave a neighbouring
  `other.tmp` alone to prove the path is exact.
