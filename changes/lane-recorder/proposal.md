---
slug: lane-recorder
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:52:19Z"
depends_on:
    - run-branch-materialize
    - run-policy
complexity: high
risk: medium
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
