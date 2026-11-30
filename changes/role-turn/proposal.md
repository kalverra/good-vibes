---
slug: role-turn
status: implementing
created: "2026-11-30"
summary: Give orchestration one Turn module that runs a role's turn end to end and enforces what that turn may change.
depends_on:
    - checkpoint-writer
area: orchestration
complexity: high
risk: high
---

# One module runs a role's turn and guards what it may change

## Context

A [Turn](../../GLOSSARY.md#turn) is one harness invocation. Around that call, the run must do the same things every
time: write the transcript, add the blocker request to the prompt, replay or settle a pending prompt on resume, read and
save the session, record usage, save the step, settle the [Blocker](../../GLOSSARY.md#blocker), and undo what the role
was not allowed to change.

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
- Saves still go through the [Lane recorder](../../GLOSSARY.md#lane-recorder), and a reviewer batch still saves its step
  once before its goroutines start.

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
