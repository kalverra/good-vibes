---
id: adr-handoff-checkpoint
title: Include the phase handoff in the commit
type: decision
summary: Re-snapshot the phase's last checkpoint after the handoff and reviewer notes are written, so the checkpoint tree contains them.
area: runs
closed: "2026-10-29"
---

# Include the phase handoff in the commit

## Context

An orchestrated run writes its phase handoff after the last task is approved. `good-vibes commit` replays the run from
its task checkpoints, and none of them contains that handoff. The branch a user merges therefore has every task but the
final phase's handoff, and `good-vibes done` archives a change whose handoff stayed behind in the run worktree.

The same gap hides any design correction the worker makes at phase end.

The last checkpoint of a phase is written on task approval, before the handoff and the design corrections. The replay
cannot see files written after it, so the documented "handoff at phase end" never reaches the branch.

## Goals and non-goals

Commit the phase handoff and design updates into the final phase checkpoint. Non-goals: altering intermediate task
checkpoint commits.

## Decision

Re-snapshot the phase's last checkpoint after the handoff and reviewer notes are written, so the checkpoint tree
contains them. Replay then carries the handoff, the run log, and the design corrections into the branch, and the
worktree and the branch agree when the run ends.
