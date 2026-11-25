# Close-out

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
- **Easier:** one save serves both lane kinds. A lane differs only in the record its recorder copies into, and the
  old `saveLocked` leak that needed the caller's lock is gone.
- **Easier:** one lock order, the run lock then the window lock, with the encode inside both. "Do not save while
  reviewers record usage" is now a lock instead of a comment.
- **Easier:** a stop refreshes every live lane's in-flight window, closing the `usage-rollup` follow-up.
- **Harder:** the recorder now holds events, saving, the usage window, and stop together. A change to one can move the
  lock timing of the others.
- **Harder:** reviewer usage writes can wait behind an in-flight encode. Encodes are small and rare next to a turn.
- **Harder:** the run lock still guards wall, grid, and landing reads, so a reader must know those holds only read.
- **Harder:** a stop copies another lane's window but not its cursor, because that lane's goroutine writes the rest
  without the run lock. The stopped record deliberately says less than a full snapshot.
- **Revisit:** some cursor writes still bypass the recorder and the run lock: pending role, sessions, verify and
  attempt budgets, checkpoints, and lane status. The one-lock rule covers saves and the moved writes, not every field.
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
