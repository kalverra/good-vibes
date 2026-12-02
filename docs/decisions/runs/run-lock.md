---
id: adr-run-lock
title: Stop two runs from driving one change
type: decision
summary: Give each run an exclusive claim on its change for as long as a process drives it.
area: runs
closed: "2026-10-29"
---

# Stop two runs from driving one change

## Context

`good-vibes implement <slug> --mode` reads the newest run record before it starts. That check catches the common
mistake, starting a second run after one is already going, but it is only a read. Two shells that start close together
both see no run and both proceed. They then share one worktree, one branch, and one state file: each loop ticks boxes,
writes checkpoints, and commits from a position the other just changed. The record cannot say which process owns the
work, so the damage is quiet and hard to unwind.

`docs/concepts/orchestrated-runs.md` says "There is no lock file. Do not start two runs for the same change at once."
That puts the burden on a person who may be in another terminal, a script, or a Herdr pane they forgot.

Nothing claims a change while a run drives it. The state file describes what the run did, not who may change it, so a
second process is refused only when it happens to read after the first one wrote. A person also cannot tell a live run
from one whose process died without recording a stop.

## Goals and non-goals

Prevent concurrent runs on the same change with run lockfiles. Non-goals: distributed cross-machine run synchronization.

## Decision

Give each run an exclusive claim on its change for as long as a process drives it. A second start or resume fails before
it touches the worktree and names the live owner, so the person knows where to look. The claim is released on exit,
including Ctrl-C, and a claim left by a process that is gone does not block forever: the binary tells a live owner from
a stale claim instead of guessing. The existing state check stays as the fast, clear error it is today.
