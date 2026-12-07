# Phase 2 fix note

## Done

- Setup resolves and validates the reviewer prompts before `EnsureWorktree`, in both a fresh run and a resync, using the
  base already known (`repo.Head()` or the saved base). A bad override or a tripped `.Context`/`.Rules` guard now stops
  a fresh run before a branch, worktree, or copied change exists.
- A reused run branch that moves the base reloads the prompts before the change copy is written, so the branch head's
  `REVIEW.md` files are the ones the run applies. Both loads share `runner.loadPrompts`.
- `TestRunReloadsRootRulesFromReusedBranch` now pins the success path: a root `REVIEW.md` that only the reused branch
  head holds reaches every reviewer prompt, and the run's base is that head.
- `TestRunReusedBranchChecksRulesGuard` pins the failure path: a reviewer override without `.Rules` loads on the
  starting base, then fails at the branch-head reload naming the nested file, before the change copy lands.
- The `.Context` guard is recorded per template next to `.Rules` and re-runs on the base-sync reload, so a root
  `REVIEW.md` that lands later cannot be silently dropped.
- `review.ReviewFileName` is the one definition of the file name; the docs tree and the root-doc lint list both use it.
  `Stack.Scoped` loses its unreachable root-file branch and the `"."` handling that came with it.
- New tests pin that a bad prompt leaves no worktree or branch and that a whole-project list from a project subfolder
  stays project-relative with files outside the folder left out.

## Deviations

None.

## Open issues

- A reused branch parses the prompt templates twice: once for the main tree's head and again for the branch head. The
  second parse only runs when the two bases differ.

## Next-phase notes

- `runner.loadPrompts` is the one place setup and resync validate the reviewer prompts; new guarded inputs belong there
  with the load-time and reload checks.
- `good-vibes standards` can read `review.Load` directly; the lane cache only covers a base that moved after prompt
  load.

## Commit

test(setup): cover reused-branch review rules

A reused run branch moves the base after the prompts first load, and that reload had no test. The new cases show the
branch head's root rules reach the reviewers and that a missing `.Rules` override stops the run before the change copy.
