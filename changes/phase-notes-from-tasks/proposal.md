---
slug: phase-notes-from-tasks
status: implementing
created: "2026-11-11"
effort: medium
---

# Write handoff notes while the task's context is live

## Context

Each task starts a fresh worker session, and each phase ends with one more fresh session that writes the phase handoff.
The first rule is right. The second pays for a cold start to recover knowledge the last worker already had.

In run `20261111-190140-usage-breakdown`, four of the nine agent sessions were handoffs. They took 14.5 of 58 minutes.
Each one rebuilt context from scratch: 13 to 15 steps of re-reading the design, the diff, and the code before writing a
word, then re-running tests the gate had just passed. The facts they needed most, where the work drifted from the design
and why, lived only in the previous worker's conversation. A fresh agent can see what changed but has to guess why.

We also checked the obvious fixes for context in general:

- **Keep sessions until a token cap.** Carrying the previous session into the next one would have cost 1.4x to 16x
  more tokens than letting the new session re-read what it needed. Carried context is re-read on every step;
  orientation is paid once. Consecutive tasks reused only 1 to 5 of the 7 to 17 files they read. Sessions ended at 45k
  to 128k tokens, so no sensible cap would have fired, and "fresh only at the cap" becomes "always carry", which is
  what grew one earlier run to 511k.
- **Trigger the harness's compaction (`/compact`).** It is a full model call over the whole context, takes tens of
  seconds, drops detail unpredictably, differs per harness, and the next task still pays for the summary on every
  step. Harnesses already compact on their own inside a long turn; that safety valve is enough.

So task-scoped sessions stay. The waste is at the phase end, and in each fresh task re-discovering what earlier tasks
in its phase did.

```mermaid
flowchart LR
  T1[task 1 worker] --> T2[task 2 worker] --> TN[last task worker] --> H[fresh handoff worker]
  H -. re-reads design, diff, code .-> H
  H --> N[phase handoff note]
```

## Goals and non-goals

**Why now:** handoffs are a quarter of a typical run's time, and the handoff is where knowledge is most likely lost.

**Success looks like:**

- No phase ends with a fresh agent session.
- Deviations, open issues, and next-phase notes are written by the worker that made the decisions, while its context
  is live.
- The phase handoff note keeps its sections and stays where later prompts, reviewers, the run summary, and the ADR
  close-out read it.
- A fresh task worker starts with a short brief of what earlier tasks in its phase did, and spends fewer steps
  orienting.

**Non-goals:**

- Carrying worker sessions across tasks, or a token cap that does so.
- Triggering harness compaction from the binary.
- Changing review cadence. A configured handoff review still runs, on the assembled note.
- Agent switch latency, which `faster-agent-switches` covers.

## Decision

```mermaid
flowchart LR
  subgraph Before
    A1[task worker] --> C1[checkpoint]
    C1 --> H1[fresh handoff worker writes note]
  end
  subgraph After
    A2[task worker writes task notes before it ends]:::new --> C2[checkpoint]
    C2 --> B2[binary assembles phase note]:::new
    B2 --> F2[brief for next fresh worker]:::new
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

At the end of every task, the worker writes short task notes in the same turn: deviations from the design, open issues,
notes for later tasks, and any correction to the design's approach or risks. The binary checks the notes exist and
sends the worker back once if they are missing, like a failed check. At phase end the binary writes the phase handoff
note itself: `Done` from the approved tasks, the forward-looking sections from the task notes, plus the touched files
and run log it already writes. Each fresh task worker gets the notes of earlier tasks in its phase as a short brief.

This beats handing off from the last worker's live session, the other option we weighed. That still adds a turn, its
inherited context costs 2x to 7x the tokens of a cold start, and it covers only the last task's decisions. Notes from
every task cost a few steps each and catch every decision when it is freshest. The trade-off is that no agent writes an
end-of-phase synthesis. The final reviewer and the next phase still read every note, and the binary writes the factual
parts. Effort is medium: the change crosses the worker prompt, the task approval rule, handoff assembly, the reviewer
and summary readers, and resume, but each piece follows an existing pattern.
