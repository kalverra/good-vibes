# Design: Name llms.txt after the main project

## Context

`docs index` and `check` both pass `filepath.Base(projectDir)` to the docs package. In a linked worktree that is
the worktree folder, `.good-vibes/worktrees/<slug>`. Git knows the main worktree: `git worktree list --porcelain`
prints it first, and it is the checkout a person thinks of as the project.

## Approach

Add `Repo.ProjectName()` to `internal/gitx`:

```go
func (r *Repo) ProjectName() string
```

It runs `git worktree list --porcelain`, reads the first `worktree <path>` line, and returns that path's base
name. Outside a git repository, or when the output has no worktree, it falls back to the base name of `r.Dir`.
The main worktree comes first in git's output, so a run worktree and the main tree agree.

Call it from both places that name the index:

- `internal/cli/docs_cmds.go` for `docs index`.
- `internal/check/check.go` for the freshness comparison.

One helper means the writer and the checker cannot drift, which is what caused the false warning.

## Risks

- A repository with only a bare worktree has no directory name. The fallback keeps the old behavior.
- A project renamed on disk keeps its new name; the index title changes in the next run. That is correct.
- Tests that pass a temp dir outside git keep their base-name behavior.

## TODO

### Phase 1: Main worktree name

- [x] Add `gitx.Repo.ProjectName` with a worktree test
- [x] Use it in `docs index` and the check's index comparison
- [x] Test the index title and freshness inside a linked worktree
- [x] Docs: none (the config and command references already describe the index)
