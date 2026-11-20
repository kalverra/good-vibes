# Close-out

## Consequences

Approved orchestrated runs now finish in one pass: ADR generation, docs index refresh, and change-folder removal happen inside the run worktree before replay, so local merges, checkouts, and PR branches land without a manual `good-vibes done` or a second signing step. Moving ADR provenance helpers into the shared change package also eliminates drift between `good-vibes done` and automated close.

On the other hand, status inspection, resume, and landing can no longer assume `changes/<slug>/` exists in the worktree for a finished run. Run state (`Run.Close`) and `ChangeCopy` now bridge that gap across deletion and main-tree cleanup. We would also revisit passing the repository base name explicitly to `docs.Tree.WriteIndex` if index generation later derives the project name from config or git root instead of the working directory.

## Alternatives considered

- **Close inside the landing TUI on demand.** Rejected because it duplicates close orchestration across TUI, CLI, and non-interactive land paths and forces a second signing pass when commits are signed before closing.
- **Run `good-vibes done` on the main checkout after merge.** Rejected because it leaves unstaged edits on `main` that require a manual commit, and it fails PR workflows that need the ADR committed on the feature branch before pushing.
- **Fold close edits into the last task checkpoint.** Rejected because deleting `changes/<slug>/` in the last task commit erases `proposal.md` and `design.md` from every commit on the branch when the change was untracked on `main`, breaking `good-vibes pr-body` permalinks.

## Implementation notes

- `git read-tree --reset -u` does not remove untracked files created by `plan.Apply()` (such as a partial ADR), so auto-close rollback stages all worktree files before resetting to the pre-close tree.
- Resuming a run after auto-close previously failed when setup, loop, and completion tried to validate the deleted `changes/<slug>/` folder; those paths now bypass change-folder validation when `Run.Close` is already `closed`, and `status` retains `Done` auto-closed runs even though `changes/<slug>/` is gone from the worktree.
- Pre-feature runs and runs started with `implement.closeout.enabled` or `implement.closeout.auto_close` disabled keep `Run.Close` unset and never auto-close on resume.
- When close-out is missing or a close check refuses (such as an ADR ID collision or missing `decision` doc type), auto-close skips or rolls back softly so manual `good-vibes done` still works.
- Hand-edited files under `changes/<slug>/` on the main checkout still trigger `StaleChange` recovery during landing instead of being overwritten.

## Follow-ups

None.
