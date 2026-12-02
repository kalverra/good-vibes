---
id: adr-worktree-lifecycle
title: Worktree Lifecycle and Post-Run Landing
type: decision
summary: Treat the linked worktree as ephemeral execution state that exists only while a run has uncommitted work.
area: runs
closed: "2026-11-03"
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

## Consequences

Orchestrated runs no longer leave linked worktrees behind. `commit` removes the worktree before it replays checkpoints,
so the branch is unlocked in the main checkout. `--merge` and `--checkout` land the branch in one command, and `done`
removes any leftover worktree, `refs/good-vibes/<slug>/*` refs, and a merged local branch.

Run branches now default to the change slug, because `change.branch_prefix` defaults to empty. Projects can still set a
prefix. `status` keeps reading a finished run's worktree while it has more ticked tasks than the main copy, and prints
the command that lands the work, so progress no longer drops to `0/N` the moment a run finishes.

Two costs. A run with `implement.commit = "unsigned"` or `"sign"` removes its worktree at finish, so `status` has
nothing to read and still falls back to the main checkout's `0/N` until the branch lands. And `done` writes the ADR and
deletes the change folder before cleanup, so a cleanup failure leaves the change closed with leftover artifacts.

We would revisit the status gap first; the rest works as intended.

## Alternatives considered

- **Keep the worktree until close-out.** Rejected: Git locks a branch to one worktree, so the developer could not check
  out the run branch to review it, run the close-out, or stack a pull request. Replaying checkpoints under a live
  worktree also leaves its index and working tree out of sync with the branch.
- **Auto-merge or auto-checkout when a run finishes.** Rejected: landing is the person's decision, and pushing or
  opening pull requests was explicitly out of scope.
- **Keep the `gv/` default prefix.** Rejected: the slug already names the change, and the prefix only adds noise. The
  setting stays for projects that want a namespace.
- **Flip `status` back to the main checkout as soon as a run is done.** Rejected: that reports `0/N` right after a
  finished run. Comparing ticked task counts between the worktree and the main copy keeps the better number without a
  new state marker.
- **Replay checkpoints without removing the worktree first.** Rejected: `update-ref` moves the branch out from under the
  worktree's index and working tree, so the worktree immediately looks dirty.

## Implementation notes

- The design named default-prefix assertions in the CLI tests that did not exist. Those fixtures only set `run.Branch`
  explicitly with `gv/` names; they now use unprefixed names.
- `RemoveWorktree` accepts paths relative to the repo root and treats a missing directory as success, then prunes.
  `MergeBranch` falls back to `--no-edit` on any `--ff-only` failure, not only a diverged history, and passes Git's
  reason through on failure.
- `done` skips run cleanup outside a git repository, because `done` already worked there and its tests rely on it. A
  `Latest` error other than `ErrNoRun` is returned rather than hidden by the fallback path.
- Phase 1's handoff claimed a clean lint run while `testifylint` failed on `assert.Equal(t, "", ...)`. Phase 2 fixed it
  with `assert.Empty`.
- `implement.commit = "none"` still writes checkpoints and keeps the worktree, so it behaves like `checkpoint` despite
  `docs/reference/config.md` saying it writes neither refs nor commits. That predates this change.
- Tests cover the five git helpers, `commit --merge`, `commit --checkout`, refusal when the worktree holds
  uncheckpointed edits, `status` before landing, and `done` cleanup. Phase 2's reviewer approved.

## Follow-ups

- Close the `status` gap for `implement.commit = "unsigned"` and `"sign"`: after the worktree is removed at finish,
  `status` falls back to `0/N` until the branch lands. A proposal could read task counts from the run branch or record
  the final count in the run state.
- Make `implement.commit = "none"` match `docs/reference/config.md` by writing no refs and no commits, or change the
  docs and setting to describe the current behavior.
- Guard `RemoveWorktree("")`: `filepath.Join(r.Dir, "")` resolves to the repository root, so an empty path would run
  `git worktree remove` against the main checkout. Every current caller passes a non-empty path, but the helper should
  reject it.
- Drop the `os.Stat` check in `done`'s cleanup and the skip-if-missing branch in `removeWorktreeForReplay`, then call
  `RemoveWorktree` directly, so stale worktree metadata is pruned when the directory is already gone.
