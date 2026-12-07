# Phase 2 fix note

## Done

- A base-sync reload now keeps the standards read at start and replaces only the repo files: `review.Stack.AtRev`
  clears and rereads `Root`, `Nested`, and `Warnings`, and `loadReviewStack` calls it instead of `review.Load`. A
  standards file deleted after start no longer changes the prompt or fails the final review, and a new test deletes one
  across a sync.
- Staged diffs and changed-path lists are now project-relative: `Worktree.DiffSince` and `ChangedSince` pass
  `--relative`. A project in a repo subfolder matches its nested `REVIEW.md` for task, phase, and final reviews, and a
  new task-review test covers it.
- The `.Context` guard recomputes its remedy from the stack it checks and names the root `REVIEW.md` as a source. The
  reload test asserts the error points at the file and no longer suggests clearing `review_context`.
- Setup still resolves and validates prompts before `EnsureWorktree`, and a reused branch that moves the base reloads
  them before the change copy. The `.Context` and `.Rules` guards re-run there, and both loads share
  `runner.loadPrompts`.
- `review.ReviewFileName` remains the one definition of the file name; `Stack.Scoped` keeps its simplified matching, and
  tests pin that a bad prompt leaves no worktree or branch and that project-list origins stay project-relative.

## Deviations

None.

## Open issues

- A reused branch parses the prompt templates twice: once for the main tree's head and again for the branch head. The
  second parse only runs when the two bases differ.
- `--relative` also leaves files outside a project subfolder out of a staged diff. That matches the project scope the
  packet and `.Rules` selection already use.

## Next-phase notes

- `runner.loadPrompts` is the one place setup and resync validate the reviewer prompts; new guarded inputs belong there
  with the load-time and reload checks.
- `good-vibes standards` can read `review.Load` directly; a mid-run reload uses `Stack.AtRev` so configured files are
  never reread.

## Commit

fix(review): keep standards, match subfolder rules

A base-sync reload used to reread configured standards files, so an edit or deletion mid-run could change the final
review or stop it. Diffs in a repo subfolder also kept repo-root paths and never matched nested rules, and the context
guard suggested fixes that could not clear a root `REVIEW.md`.
