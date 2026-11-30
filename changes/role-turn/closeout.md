# Close-out

## Overview

Every role turn now enters through one Turn module. Callers pass a `turnSpec` and a may-touch policy; `takeTurn` runs
one turn and `takeTurns` runs a reviewer batch. Both own the request, session, pending replay, step save, events,
blocker outcome, and the Turn guard, and the guard runs on success, block, and failure. The last hand-written marker
writes, at phase end and phase start, now go through `abandonTurn` and `resetMarkers`.

```mermaid
flowchart LR
  subgraph before[Before]
    B1[worker, close-out, review callers] --> B2[three turn copies]
    B2 --> B3[blocker helpers, 14 call sites]
    B1 -.->|snapshot by hand| B4[three guards, success only]
  end
  subgraph after[After]
    A1[worker, close-out, review callers] -->|turnSpec + mayTouch| A2[Turn module]
    A2 --> A3[harness adapter]
    A2 --> A4[blocker and pending rules]
    A2 --> A5[Turn guard: every outcome]
    A2 --> A6[lane recorder]
    A2 -->|result or stop| A1
    A7[endPhase, beginPhase] -->|abandonTurn, resetMarkers| A4
    BATCH[reviewer batch] -->|takeTurns: one snapshot, one save| A2
  end
  classDef new stroke-width:3px
  class A2,A5 new
```

## Consequences

- **Easier:** One place now answers what happens around a harness call: transcript, blocker request, pending replay,
  session, usage, step save, marker settle, and guard. A fix to a blocker or resume rule lands once.
- **Easier:** Ticks, branch moves, reviewer edits, and close-out strays are undone after a blocked or failed turn too, so
  a resume no longer starts from a state the role was forbidden to leave.
- **Easier:** A single turn and a reviewer batch are testable against a small fake adapter, without starting a run and
  its fake-harness knobs.
- **Harder:** `turnSpec` carries every knob a role has, including a `batch` flag, so adding a role or a field touches one
  shared struct. The spec's comments are the only map of which fields a role needs.
- **Harder:** A batch guard sees one shared worktree, so an edit cannot be blamed on one reviewer. That is why the batch
  stops on the first reviewer edit rather than identifying the author.
- **Harder:** The guard now reasons about git tree and head snapshots inside the turn, which is less obvious to debug than
  a caller's hand-taken snapshot. A wrong snapshot still loses work.
- **Revisit:** Whether `takeTurns` should keep returning one batch error while each `turnResult` carries its own, now that
  a batch can have several failures.
- **Revisit:** Whether the reviewer session display event belongs in `takeTurns`; it still sits in `runReviewers` to hold
  the round-trace order.

## Alternatives considered

- **Extract only the shared request build.** Rejected: the blocker outcomes and guards are where the bugs were, and they
  would have stayed in every caller.
- **One Turn type per role.** Rejected: worker, close-out, and reviewer differ only in what a failure means and what they
  may touch, which a returned failure and a policy value carry.
- **Guard inside the harness adapter.** Rejected: the guard needs the design text, the branch head, and the lane recorder,
  none of which the adapter should see, and every adapter and fake would repeat it.
- **One guard per reviewer.** Rejected: parallel reviewers share a worktree, so a per-reviewer snapshot would blame the
  wrong turn.
- **Keep a separate close-out runner.** Rejected: its body was the worker turn minus the stop on a harness error, so it
  became `takeTurn` with `mayTouchPath(closeout.md)` and a caller that keeps the failure.
- **Reset the whole close-out flow in `closeoutAttempt`.** Rejected during implementation: the attempt cannot know the
  first turn's tree. `closeoutResult` carries `before` and `writeCloseout` performs the whole-flow reset.

## Implementation notes

- The plan put the close-out's whole-flow reset in `closeoutAttempt`. The first attempt's tree is only known to
  `writeCloseout`, so the reset moved there and the design was corrected.
- `turnResult` gained an `err` field. One batch can have several failed turns while `takeTurns` returns a single error, so
  each failed turn keeps its own and `runReviewers` words it as `reviewer N`.
- The path guard originally compared the whole tree, so a close-out that wrote only its file looked changed, was reset,
  and warned. `guardPath` now lists the changed paths first, and a turn that wrote only its own file passes untouched.
- A blocked turn saves its pending marker and blocker even when the guard stops, so a resume keeps the question and never
  replays the prompt.
- A batch with both a failed and a blocked reviewer still saves no marker for the blocked reviewer; the failure stop wins,
  matching the old path.
- `endPhase` and `beginPhase` keep their old behavior. `abandonTurn` drops a stale worker marker, its blocker, and its open
  window unless the step is `close-out`; `resetMarkers` wipes both at a phase start.

## Follow-ups

- Decide what a batch with both a failed and a blocked reviewer should leave, then save the blocked reviewer's pending
  marker and blocker if the block should survive. Today the failure stop drops them, so a resume loses the question.
- Move the reviewer session display event into `takeTurns` if the round-trace order can absorb it, leaving
  `runReviewers` with only archiving, verdict parsing, and done events.
- Review the status read models that still clone a blocker for display, the last `.Blocker` readers outside `turn.go` and
  `state.go`, and decide whether they should share a read helper.
