# Task 3

## Done

- `review.Load` now takes per-entry origins, a `*gitx.Repo`, and a revision, and reads the root and nested
  `REVIEW.md` files at that revision. The root joins `Stable()`; nested files sort by folder depth then path.
- Added `Stack.Scoped(paths)` and `RulesBlock`, with tests for folder matching, root exclusion, long-file warnings, and
  reading the revision instead of the worktree.
- The lane caches the stack per base commit and reloads it when a base sync moves the base, so the final review reads
  rules that landed on the base branch.
- Every task, phase, handoff, and final reviewer turn gets `.Rules`; each packet gets `rules.md`. The block inlines
  under 24 KiB and otherwise lists the files with the saved path. Handoff reviews save under `handoff-p<N>/rules.md`.
- Override validation rejects a custom reviewer, handoff, or final template that omits `.Rules` while the base holds a
  nested file. Docs updated in `ARCHITECTURE.md`, `docs/concepts/orchestrated-runs.md`, and `defaults.toml` (regenerated
  into `docs/reference/config.md`).

## Deviations

- `rules.md` contains the nested files only, not the root. `Stable()` already carries the root into `.Context`, so
  including it again would duplicate it on fresh turns. Nested files still render root-to-deepest.
- Handoff reviews have no diff packet, so their rules file lives at `handoff-p<N>/rules.md` in the run folder.
- `review.Load` reads through `FilesAt(rev).ReadFile` rather than `Repo.FileAt`: `FileAt` takes a repo-root path, while
  `FilesAt` handles a project subfolder and returns project-relative paths.
- `gitx.RevFiles.List` no longer asks for `--full-name` and trims the project prefix; git already reports paths relative
  to the working directory. That removed one git process per list. The run git budget moved from 65 to 66 for the one
  `ls-tree` a run now needs to find `REVIEW.md` files at its base.
- Per-entry origins are plumbed through `review.Load`, but the run still passes nil until phase 3 can supply
  `Loaded.ListOrigins`.

## Open issues

- The review stack is cached per lane and keyed by `run.Base`; a base sync reloads it and re-renders the final reviewer's
  system text. A custom template with `.Rules` is required only at setup, so a nested file that appears only after a
  sync could reach a template that does not render it.
- `Source.Origin` for repo files is the full base revision. Phase 3 will likely shorten it for display.
- New tests start real `git` processes through `exec`, as the existing orchestrate budget tests do.

## Next-phase notes

- Phase 3 can pass per-entry origins into `review.Load`; `Source.Origin` already carries the configured layer or the
  base revision. `Loaded.ListOrigins` is available but not currently on `orchestrate.Options`.
- The `standards` command can reuse `review.Load` with a `*gitx.Repo` and `--rev`, and `review.RulesBlock` for `--full`.
- Use `review.ResolvePath` for any new path input; do not add another `~/` check.

## Commit

feat(review): read REVIEW.md from the run base

Reviewers now apply repo-local rules without letting the worker edit the rules it is judged by. Reading at the base keeps
the review stable and makes a synced base's rules take effect before the final gate.
