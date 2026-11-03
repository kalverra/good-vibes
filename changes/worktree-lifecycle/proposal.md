---
slug: worktree-lifecycle
status: implementing
created: "2026-11-02"
---

# Worktree Lifecycle and Post-Run Landing

## Context

Orchestrated runs create a linked Git worktree for each change, but nothing in the CLI ever cleans that worktree up when
the run finishes. That leaves four problems after a run completes:

1. **Orphaned worktrees and refs.** Worktree folders and hidden checkpoint refs stay on disk and in Git forever, even
   after the change is closed.
2. **Locked branches.** While the linked worktree exists, Git locks the change branch to that folder. A developer cannot
   check out the branch in their main workspace to inspect it, run the close-out skill, or stack a pull request.
3. **Out-of-sync worktrees after commit.** Replaying checkpoints updates the branch pointer directly without updating
   the worktree index or working tree. Inside the worktree, Git status immediately looks dirty and out of date.
4. **Split-brain state between completion and merge.** The worker ticks tasks and writes phase handoffs inside the
   worktree. The moment the run status flips from running to done, `status` and `done` switch back to reading the main
   checkout, where tasks are still unticked and handoffs do not exist. In addition, the default `gv/` branch prefix adds
   visual noise to branch names when the slug already identifies the change.

## Goals and non-goals

**Goals:**

- Drop the default `gv/` branch prefix so orchestrated runs use `<slug>` as the branch name by default while keeping the
  prefix configurable.
- Treat the run worktree as temporary scratch space: remove it automatically once its checkpoints are committed to the
  branch so the branch is unlocked in the main checkout.
- Let `commit` optionally bring the completed branch into the main checkout in one step (either by
  fast-forwarding/merging into the current branch or by checking out the change branch).
- Keep `status` reading from the finished run's worktree when checkpoints have not yet been committed and merged, so
  task progress never drops back to zero right after a run finishes.
- Clean up any remaining worktree, hidden checkpoint refs, and merged change branch when `done` closes a change.
- Document the end-to-end post-run workflow in the living docs.

**Non-goals:**

- Automating `git push` or pull request creation.
- Supporting multiple simultaneous orchestrated runs for the same change slug.
- Changing how hidden checkpoint refs are recorded during an active run.

## Decision

Treat the linked worktree as ephemeral execution state that exists only while a run has uncommitted work. By default,
name the run branch after the change slug with an empty branch prefix. While a run is active—or after it finishes but
before its checkpoints are replayed onto the branch and brought back to the main tree—`status` reads the worktree copy
so progress reporting stays accurate.

When `commit` (or `sign`, or an automatic commit mode at the end of `implement`) replays checkpoints onto the change
branch, remove the linked worktree first. All work is already captured in checkpoint refs and replayed commits, and
removing the worktree both avoids leaving a desynchronized checkout behind and unlocks the branch for the main
repository. Add `--merge` and `--checkout` flags to `commit` so the developer can either fast-forward the completed
change into their current branch or switch to the change branch in one command.

Finally, make `done` clean up after the change: remove any leftover worktree for the slug, delete all hidden checkpoint
refs for the slug, and delete the local change branch if it is already merged into `HEAD`. This beats keeping long-lived
worktrees around until close-out because Git only allows a branch to be checked out in one worktree at a time, and
developers want to work from their primary checkout once the automated run is over.
