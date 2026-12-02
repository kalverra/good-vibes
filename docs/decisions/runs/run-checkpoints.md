---
id: adr-run-checkpoints
title: Run state, worktrees, and checkpoints
type: decision
summary: Add a run state file under `.good-vibes/runs/<id>/state.json` that records the change, mode, branch, worktree, position, sessions, and checkpoints.
area: runs
closed: "2026-10-28"
---

# Run state, worktrees, and checkpoints

## Context

An orchestrated run changes the repo many times before a person sees it. The plan says the binary alone ticks boxes,
commits, and manages worktrees, so a walk-away run never needs a YubiKey touch and never leaves a half-written commit.
The scaffolding for that is missing: there is no run state, no worktree management, and no way to turn saved work into
real commits.

`internal/gitx` can read changed files and dates. It cannot create a worktree, snapshot a tree, or replay snapshots as
commits. Nothing persists what a run has done, so a stop cannot be resumed and `good-vibes commit` and `good-vibes sign`
do not exist. The `change.branch_prefix` setting is documented but unused.

## Goals and non-goals

Track run state, worktree isolation, and task checkpoint commits for resumability. Non-goals: merging multiple
concurrent run branches.

## Decision

Add a run state file under `.good-vibes/runs/<id>/state.json` that records the change, mode, branch, worktree, position,
sessions, and checkpoints. Add worktree and snapshot operations to `internal/gitx`: create or reuse a worktree on
`gv/<slug>`, stage the tree, write a commit object, and store it under `refs/good-vibes/<slug>/task-<n>` without moving
the branch.

Add `good-vibes commit <slug> --per task|phase|squash` and `good-vibes sign <slug>`. Both replay the checkpoint trees as
real commits through the user's git config; signing is opt-in through config or `--sign`. Replaying is idempotent: the
branch is rebuilt from the run's base and the checkpoint refs every time.
