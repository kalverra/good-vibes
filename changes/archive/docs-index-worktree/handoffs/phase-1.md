# Phase 1: Main worktree name

## Done

- Added `gitx.Repo.ProjectName`. It reads the first path from `git worktree list --porcelain`, so a linked
  worktree reports the main checkout's folder name. Outside git, or with no worktree line, it falls back to the
  current folder's base name.
- `docs index` and the index freshness check both use it. The writer and checker can no longer disagree.
- Tests cover the helper at the root, inside a linked worktree, and outside git. A CLI test runs `docs index` in
  a linked worktree, checks the title is the main project's, and checks that `check` does not call the result
  stale.

## Deviations

- None.

## Open issues

- `docs index` still writes the index relative to the current tree. That is correct; only the title changes.
- A project that is only a bare repository has no main worktree folder. The fallback keeps the old behavior.

## Files touched

- `internal/gitx/worktree.go`
- `internal/gitx/worktree_test.go`
- `internal/cli/docs_cmds.go`
- `internal/cli/cli_test.go`
- `internal/check/check.go`
- `changes/docs-index-worktree/design.md`

## Next-phase notes

- None.
