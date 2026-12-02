---
id: adr-role-turn
title: One module runs a role's turn and guards what it may change
type: decision
summary: Give orchestration one Turn module that runs a role's turn end to end and enforces what that turn may change.
area: orchestration
touched:
    - GLOSSARY.md
    - internal/orchestrate
related:
    - glossary
    - orchestrated-runs
    - run-state
closed: "2026-11-30"
builds_on:
    - adr-checkpoint-writer
---

# One module runs a role's turn and guards what it may change

## Context

A [Turn](../../../GLOSSARY.md#turn) is one harness invocation. Around that call, the run must do the same things every
time: write the transcript, add the blocker request to the prompt, replay or settle a pending prompt on resume, read and
save the session, record usage, save the step, settle the [Blocker](../../../GLOSSARY.md#blocker), and undo what the
role was not allowed to change.

Today three copies do this work, and each does it a little differently:

- The worker turn, used for tasks, note fixes, phase review fixes, integration, and the final gate fix.
- The close-out turn. Its own doc comment calls it "the worker turn without its stop on a harness error". The two bodies
  are almost line for line the same.
- The reviewer batch, about 150 lines that rebuild the request, the pending check, the three blocker outcomes, the
  session writes, and the session events for several roles at once.

The blocker rules (resume a pending prompt, clear the blocker, clear both markers, stop blocked) have fourteen call
sites across these copies. Two more places edit the markers by hand: the phase end drops a stale worker marker unless
the step is close-out, and a phase start wipes both. Blocker bugs keep coming back in this seam: `acec4f6`, `8ce1216`,
`a1cb32c`, and `8326731` each fixed a blocker or resume path in one copy.

What a turn may change is decided in four places, by hand:

| Role | Rule today | Where it lives |
|---|---|---|
| Worker | edit the tree, but not TODO ticks or the branch | a post-turn step that reverts ticks and rewinds the branch, fed the design text before the turn |
| Reviewer | change nothing | each review caller snapshots the tree, then a shared check resets and stops |
| Close-out | write one file | a close-out guard that keeps that file and resets the rest, plus a reset after a failed attempt |

Each guard runs only on the success path. A worker or reviewer turn that blocks or fails returns before its guard, so a
tick or a reviewer edit made before the block survives into the resume.

```mermaid
flowchart LR
  W[worker callers x5] --> RW[worker turn copy]
  C[close-out] --> RC[close-out turn copy]
  RV[review callers x4] --> RR[reviewer batch copy]
  RW --> H[harness call]
  RC --> H
  RR --> H
  RW --> B[blocker helpers]
  RC --> B
  RR --> B
  RW -.-> G1[ticks and branch guard]
  RC -.-> G2[one-file guard]
  RR -.-> G3[no-change guard]
  W -.->|design text before| G1
  RV -.->|tree before| G3
  C -.->|tree before| G2
```

Testing any of this needs a whole run. A blocked-then-resumed turn is tested by starting a run, blocking it, and
resuming it with new roles, through a fake harness with about 25 knobs.

## Goals and non-goals

**Why now:** blocker fixes keep landing in one copy and missing another, and the sibling `checkpoint-writer` change is
already reshaping the lane code these copies live in.

**Success looks like:**

- One Turn module runs every role turn: worker, close-out, final gate fix, integration, and reviewer batches. Each
  caller makes one call with a role, a prompt, and what the turn may change.
- The blocker and pending rules live in that module. No caller reads or writes the pending or blocker markers directly.
- What a turn may change is one declared policy per call, and the guard runs on every outcome: success, block, or
  failure.
- Tests drive one turn against a fake harness adapter without a run: blocked, then resumed, then cleared; a reviewer
  edit gets reset; a close-out that writes a stray file keeps only its file.
- Saves still go through the [Lane recorder](../../../GLOSSARY.md#lane-recorder), and a reviewer batch still saves its
  step once before its goroutines start.

**Non-goals:**

- Changing the harness adapter interface or any adapter.
- Changing the round loop, the no-change progress guard, or the failure fingerprint from `stop-stalled-turns`. They
  judge across turns, not inside one.
- Changing prompts, verdict parsing, or the per-turn pre-checks from `implement-prechecks`. Pre-checks stay before the
  worker turn, where they are today.
- Changing the blocker request protocol, the saved blocker shape, or the status feed.

## Decision

### Before

```mermaid
flowchart LR
  CALLERS[worker, close-out, final, integration, review callers] --> COPIES[three turn copies]
  CALLERS -->|snapshot by hand| GUARDS[three guards, success path only]
  COPIES --> HARNESS[harness adapter]
  COPIES --> BLOCK[blocker helpers, 14 call sites]
  COPIES --> REC[lane recorder]
```

### After

```mermaid
flowchart LR
  CALLERS[worker, close-out, final, integration, review callers] -->|role, prompt, may-touch policy| TURN[Turn module NEW]
  TURN --> HARNESS[harness adapter]
  TURN --> BLOCK[blocker and pending rules, inside]
  TURN --> GUARD[Turn guard NEW: every outcome]
  TURN --> REC[lane recorder]
  TURN -->|result, or a stop| CALLERS
  classDef new stroke-width:3px
  class TURN,GUARD new
```

Add one Turn module inside orchestration. A caller hands it a role, a prompt, a step, and a may-touch policy: everything
but ticks and the branch, nothing, or one path. The module owns the transcript, the blocker request, the pending replay,
the session, usage, the step save, the blocker outcome, and the Turn guard, and returns either the turn's result or a
stop. A reviewer batch is one call that takes several turns and keeps today's save-once-then-run order. The harness
adapter stays the seam, so a test drives the module with a small fake adapter.

This beats extracting only the shared harness call: the blocker rules and the guards are where the bugs are, and they
would stay spread across callers. It beats one module per role: the three copies differ only in their error policy and
their guard, which two small parameters carry. It beats a guard in the harness adapter: the guard needs run state the
adapter must not see, and every adapter would repeat it.

Complexity is high: the worker must keep the exactly-once prompt rule across block, failure, and resume, keep the
recorder's save order around parallel reviewer goroutines, and reason about git tree snapshots, where a surface fix
hides a replayed prompt or a lost edit. Risk is high: a wrong policy or reset loses a worker's edits or keeps a
reviewer's, and a wrong marker replays or drops a live turn, all in persistent run state and git worktrees. The run,
resume, blocker, and close-out tests cover the current behavior and stay as the regression net, and the change adds
direct Turn tests.

It moves turn work inside one package and changes no module's responsibility, invariant, or defined term, so it amends
no high-level doc. It coins "Turn guard" and "May-touch policy", which the design adds to the glossary.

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
- **Easier:** Ticks, branch moves, reviewer edits, and close-out strays are undone after a blocked or failed turn too,
  so a resume no longer starts from a state the role was forbidden to leave.
- **Easier:** A single turn and a reviewer batch are testable against a small fake adapter, without starting a run and
  its fake-harness knobs.
- **Harder:** `turnSpec` carries every knob a role has, including a `batch` flag, so adding a role or a field touches
  one shared struct. The spec's comments are the only map of which fields a role needs.
- **Harder:** A batch guard sees one shared worktree, so an edit cannot be blamed on one reviewer. That is why the batch
  stops on the first reviewer edit rather than identifying the author.
- **Harder:** The guard now reasons about git tree and head snapshots inside the turn, which is less obvious to debug
  than a caller's hand-taken snapshot. A wrong snapshot still loses work.
- **Revisit:** Whether `takeTurns` should keep returning one batch error while each `turnResult` carries its own, now
  that a batch can have several failures.
- **Revisit:** Whether the reviewer session display event belongs in `takeTurns`; it still sits in `runReviewers` to
  hold the round-trace order.

## Alternatives considered

- **Extract only the shared request build.** Rejected: the blocker outcomes and guards are where the bugs were, and they
  would have stayed in every caller.
- **One Turn type per role.** Rejected: worker, close-out, and reviewer differ only in what a failure means and what
  they may touch, which a returned failure and a policy value carry.
- **Guard inside the harness adapter.** Rejected: the guard needs the design text, the branch head, and the lane
  recorder, none of which the adapter should see, and every adapter and fake would repeat it.
- **One guard per reviewer.** Rejected: parallel reviewers share a worktree, so a per-reviewer snapshot would blame the
  wrong turn.
- **Keep a separate close-out runner.** Rejected: its body was the worker turn minus the stop on a harness error, so it
  became `takeTurn` with `mayTouchPath(closeout.md)` and a caller that keeps the failure.
- **Reset the whole close-out flow in `closeoutAttempt`.** Rejected during implementation: the attempt cannot know the
  first turn's tree. `closeoutResult` carries `before` and `writeCloseout` performs the whole-flow reset.

## Implementation notes

- The plan put the close-out's whole-flow reset in `closeoutAttempt`. The first attempt's tree is only known to
  `writeCloseout`, so the reset moved there and the design was corrected.
- `turnResult` gained an `err` field. One batch can have several failed turns while `takeTurns` returns a single error,
  so each failed turn keeps its own and `runReviewers` words it as `reviewer N`.
- The path guard originally compared the whole tree, so a close-out that wrote only its file looked changed, was reset,
  and warned. `guardPath` now lists the changed paths first, and a turn that wrote only its own file passes untouched.
- A blocked turn saves its pending marker and blocker even when the guard stops, so a resume keeps the question and
  never replays the prompt.
- A batch with both a failed and a blocked reviewer still saves no marker for the blocked reviewer; the failure stop
  wins, matching the old path.
- `endPhase` and `beginPhase` keep their old behavior. `abandonTurn` drops a stale worker marker, its blocker, and its
  open window unless the step is `close-out`; `resetMarkers` wipes both at a phase start.

## Follow-ups

- Decide what a batch with both a failed and a blocked reviewer should leave, then save the blocked reviewer's pending
  marker and blocker if the block should survive. Today the failure stop drops them, so a resume loses the question.
- Move the reviewer session display event into `takeTurns` if the round-trace order can absorb it, leaving
  `runReviewers` with only archiving, verdict parsing, and done events.
- Review the status read models that still clone a blocker for display, the last `.Blocker` readers outside `turn.go`
  and `state.go`, and decide whether they should share a read helper.
