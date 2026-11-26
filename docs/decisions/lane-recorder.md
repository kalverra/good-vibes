---
id: adr-lane-recorder
title: One recorder for lane position, events, and saves
type: decision
summary: Give each lane one recorder that owns its progress record, usage window, events, and saving, behind a small interface.
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/orchestrate
    - internal/orchestrate/testdata/round_trace
    - internal/tui
related:
    - commands
    - glossary
    - herdr
    - orchestrated-runs
area: orchestration
closed: "2026-11-25"
---

# One recorder for lane position, events, and saves

## Context

The `lane-ownership` decision left one difference between the run lane and a group lane: where progress is saved. The
code that records a lane's progress did not follow. Two objects still record it, the runner and the lane, and each has
its own way to send events, show progress, save, and stop.

- **Two event builders.** The lane fills an event with its position, attempt, verify failures, verify budget, and lane
  number. The runner builds a thinner event from the run cursor with none of those. Run start, phase start, roles, log
  lines, state, progress, stop, and done go through the runner. Task, worker, verify, review, usage, and check events go
  through the lane. So what an event carries depends on which path sent it.
- **A likely bug from that split.** The dashboard reads verify failures from every event, and a zero clears the count.
  After a failed verify, the next run-lane save sends a runner event with zero failures, so the dashboard drops
  `verify 1/3` while the loop still counts it. In a parallel group, runner events also carry the run cursor's phase, not
  the lane's. The design should prove this with a failing test first.
- **Two save paths, three locks, rules in comments.** The runner's save and stop take the run lock and snapshot only the
  run lane's in-flight window. A group lane's save takes the run lock through a different runner method. The lane takes
  the run lock itself to set the step and to copy check rows, takes the event lock to send progress, and takes its own
  task lock for the usage window. The rule that keeps parallel reviewers safe ("save once before the goroutines") lives
  in a comment.
- **A wide progress seam.** The progress store has nine methods over two record shapes. One of them, `saveLocked`, is
  only correct when the caller already holds the runner's lock, so the lock leaks through the seam.
- **A known gap.** The `usage-rollup` decision lists a follow-up: a stop during a parallel group snapshots only the run
  lane's window, so each group lane reports a stale duration until it saves again.

```mermaid
flowchart LR
  LOOP[run loop] --> RSAVE[runner: save, stop, observe, progress]
  LANE[lane steps] --> LSAVE[lane: save, stop, observe, progress, setStep, updateChecks]
  RSAVE -->|run lock, run-lane window only| STORE[run record]
  LSAVE -->|run lock via store or by hand| STORE
  RSAVE -->|thin event| OBS[observer and display]
  LSAVE -->|full event| OBS
  LSAVE --> PROG[progress store: 9 methods, saveLocked]
  PROG --> STORE
```

## Goals and non-goals

Parallel lanes, live check rows, and the run view all write or read the same record through this code. Each new event
field or save rule now has to land twice and match a lock rule nobody enforces. Fixing it now, right after `run-policy`
and `run-branch-materialize` settle the budgets and commits this code reads, keeps the fix small.

Success looks like this:

- One recorder per lane owns the lane's position, its usage window, event emission, and saving, under one lock rule. The
  run lane and every group lane use it; they differ only in where it saves, as `lane-ownership` decided.
- Every event a run sends, from the loop or a lane, is built in one place and carries the same position fields.
- No caller outside the recorder takes the run lock or the event lock, and no seam method needs a lock held by its
  caller.
- A stop snapshots every live lane's window, closing the `usage-rollup` follow-up.
- Tests drive the recorder directly: event content, the dashboard verify count across a save, a stop during a group, and
  parallel reviewer usage under the race detector.

Non-goals:

- Reopening `lane-ownership`. There is still one lane type; this change gives it one recorder, not two lane kinds.
- The run policy: round, verify, and cadence budgets. The recorder reads them from `run-policy`.
- Turning checkpoints into commits or the run's branch head. That is `run-branch-materialize`; the recorder calls it.
- Closing a change after a run. That is `close-step`.
- The usage value and rollup rules from `usage-rollup`, the `state.json` layout, the event wire shape, and the status
  feed. Events gain consistent values, not new fields.
- The check-slot wait that `shared-check-slots` adds to the gate. Its check rows go through the recorder like any other.

## Decision

Give each lane one recorder that owns its progress record, usage window, events, and saving, behind a small interface.
The runner's loop-level events go through the run lane's recorder, so one builder fills every event. The progress store
shrinks to the part that really differs: which record to read and write.

### Before

```mermaid
flowchart LR
  LOOP[run loop] --> R[runner: observe, progress, save, stop]
  LANE[lane] --> L[lane: observe, progress, save, stop, setStep]
  R -->|thin event| OBS[observer]
  L -->|full event| OBS
  R -->|run lock| REC[run record]
  L -->|run lock by hand, saveLocked| REC
```

### After

```mermaid
flowchart LR
  LOOP[run loop] --> RL[run lane recorder]
  LANE[lane steps] --> REC2[lane recorder NEW: position, window, events, save]
  RL --- REC2
  REC2 -->|one event builder| OBS[observer]
  REC2 -->|one lock rule| SINK{where it saves}
  SINK --> RUNREC[run record]
  SINK --> LANEREC[lane record]
  STOP[stop] -->|snapshot every lane window NEW| REC2
```

This beats moving the runner methods onto the lane by hand: the lock rules would still be spread over call sites. It
beats a second lane type per kind, which `lane-ownership` already rejected. It beats only fixing the dashboard count,
because the next event field would split the same way.

Complexity is high: the worker must reason about three locks, parallel reviewer goroutines, parallel lanes, and the
order of save, snapshot, and event, where a surface fix can hide a deadlock or a race. Risk is medium: the record layout
and wire shape stay the same and a mistake does not touch git, but a wrong save order loses progress on a stop or
resume. The resume, round-trace, group, and runview tests plus `go test -race` catch most of it, and the design adds
recorder tests.

It changes no module's responsibility across packages and no defined term, so it amends no high-level doc. It may coin
the glossary term "Lane recorder", which needs no declaration.

## Overview

Before, the runner and the lane each built events and saved, so an event's fields depended on which path sent it and
three locks guarded writes with rules that lived in comments. After, each lane has one recorder that builds every event,
owns the usage window, saves under one lock order, and stops through a halt that refreshes every live lane's window.

```mermaid
flowchart LR
  subgraph before["Before"]
    direction TB
    BL[run loop] --> BR[runner: thin events, save, stop]
    BP[group lane steps] --> BG[group save through the runner]
    BR --> BREC[(run record)]
    BG --> BREC
    BR --> BOBS[observer and display: run cursor]
    BP --> BEV[lane: full events]
    BEV --> BOBS
    BR --> BSTOP[stop refreshes the run lane window only]
  end
  subgraph after["After"]
    direction TB
    AL[run lane recorder] --> AE[one event builder: lane cursor and budgets]
    AP[group lane recorder] --> AE
    AE --> AOBS[observer and display]
    AL -->|run lock then window lock| AREC[(run record)]
    AP -->|run lock then window lock| LREC[(lane record in Run.Group.Lanes)]
    ASTOP[stop from any lane] -->|refresh every live window| AL
    ASTOP --> AP
  end
```

## Consequences

- **Easier:** one event builder means a new position field or event rule lands once and carries the sending lane's
  phase, task, round, attempt, and verify budgets, whether the loop or a step sent it.
- **Easier:** the dashboard keeps `verify 1/N` across a save, and a group lane's state event no longer jumps the view to
  the run's phase.
- **Easier:** one save serves both lane kinds. A lane differs only in the record its recorder copies into, and the old
  `saveLocked` leak that needed the caller's lock is gone.
- **Easier:** one lock order, the run lock then the window lock, with the encode inside both. "Do not save while
  reviewers record usage" is now a lock instead of a comment.
- **Easier:** a stop refreshes every live lane's in-flight window, closing the `usage-rollup` follow-up.
- **Harder:** the recorder now holds events, saving, the usage window, and stop together. A change to one can move the
  lock timing of the others.
- **Harder:** reviewer usage writes can wait behind an in-flight encode. Encodes are small and rare next to a turn.
- **Harder:** the run lock still guards wall, grid, and landing reads, so a reader must know those holds only read.
- **Harder:** a stop copies another lane's window but not its cursor, because that lane's goroutine writes the rest
  without the run lock. The stopped record deliberately says less than a full snapshot.
- **Revisit:** some cursor writes still bypass the recorder and the run lock: pending role, sessions, verify and attempt
  budgets, checkpoints, and lane status. The one-lock rule covers saves and the moved writes, not every field.
- **Revisit:** a lane that meets a halted run at its loop top sets its status and saves directly instead of calling
  `recorder.Stop`. It is deliberate, so a late lane does not join the first-reason race, but it is a second stop path.
- **Revisit:** the report and feedback events for a failed verify fire before the budget bump, so they carry the old
  count while the save right after them carries the new one.

## Alternatives considered

- **Fill lane fields at the observer, or add the missing fields to the runner's builder.** The observer has no access to
  live budgets, and a group lane's save would still read the run cursor, so the cursor mixup would survive.
- **Copy a whole live group cursor at stop.** Another lane's goroutine writes its cursor without the run lock, so the
  copy would race. Only the window is guarded, and only the window is copied.
- **Teach the dashboard to ignore a zero verify count.** Zero is a real value. A passing gate must clear the count, so
  ignoring zero would make `verify 0/N` impossible to show.
- **Move the runner's methods onto the lane by hand.** The lock rules would still be spread over every call site, which
  is the problem the change set out to remove.
- **Add a second lane type per save target.** `lane-ownership` already settled on one lane type that differs only in
  where it saves.
- **Fix only the dashboard count.** The next event field would split along the same runner/lane line.

## Implementation notes

- The design expected group recorders to register with the runner. They are built with the lane and registered only
  while `runLanes` runs the phase, so a stop sees exactly the lanes that are running. A future path that runs a group
  lane outside `runLanes` would be invisible to the halt.
- `SaveWith` sends no state trigger. The design documented the trigger only on `Save`; a verify with parallel checks
  would otherwise reload a display once per check. `saveStep` still sends it because it is `setStep` plus `Save`.
- The design's guarantee that every event after a failed `EventVerifyDone` carries the new verify count was too strong.
  The immediate report and feedback events fire before the budget bump; the guarantee starts at the save after the
  failure.
- `halt` takes the stopping recorder so `EventStopped` names the lane that asked. `snapshotWindow` was not reused:
  `refreshInto` refreshes and copies the window in one hold, so a stop never refreshes without also writing the record.
- `runner.maxRounds` had no callers left and was removed. The run lane's limits fall back to the policy before `setup`,
  so a failed start still sends budgets instead of relying on a nil guard.
- The glossary entry claims only that no other object takes the run lock to save a lane. Lanes still set some cursor
  fields directly, so a stronger claim would be false. The lock order lives in the recorder's comment.
- Round-trace goldens now carry real attempt and max verify values where they used to send zero. A view that treated
  zero as "unknown" would change, but none do.
- An unrelated whole-repo lint failure in `internal/cli/watch.go` was fixed in passing: a `ctx.Err` pre-check became a
  non-blocking select with the same behavior.

## Follow-ups

- Move the remaining cursor writes (pending role, sessions, verify and attempt budgets, checkpoints, lane status)
  through `recorder.Update` or `SaveWith`, then state the "only the recorder writes a lane's cursor" rule in the
  glossary without qualification.
- Give the late-halt path a recorder method instead of `setStatus` plus `save`, so a second stop path cannot drift from
  `recorder.Stop`'s save and halt.
- Bump the verify budget before the failed verify's report and feedback events, so every event after `EventVerifyDone`
  carries the same count the next save does.
- Consider a per-lane record guarded by the run lock so a stop can snapshot more than the window. Today only the window
  is safe to copy while another lane's goroutine is running.

## Docs checked

- docs/guides/herdr.md — still true: the diff only adds a TUI test that holds the dashboard's verify count. The guide
  makes no claim about that count that the change alters. (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: `watch.go` swaps a `ctx.Err()` check for a non-blocking select with the same
  behavior, and no `watch` flag or output changes. (claude@claude-opus-5-5)
