---
id: adr-phase-notes-from-tasks
title: Write handoff notes while the task's context is live
type: decision
summary: '```mermaid flowchart LR subgraph Before A1[task worker] --> C1[checkpoint] C1 --> H1[fresh handoff worker writes note] end subgraph After A2[task worker writes task notes before it ends]:::new --> C2[checkpoint] C2 --> B2[binary assembles phase note]:::new B2 --> F2[brief for next fresh worker]:::new end classDef new fill:#d4f4dd,stroke:#2a7 ``` At the end of every task, the worker writes short task notes in the same turn: deviations from the design, open issues, notes for later tasks, and any correction to the design''s approach or risks.'
last_verified: "2026-11-11"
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

- **Keep sessions until a token cap.** Carrying the previous session into the next one would have cost 1.4x to 16x more
  tokens than letting the new session re-read what it needed. Carried context is re-read on every step; orientation is
  paid once. Consecutive tasks reused only 1 to 5 of the 7 to 17 files they read. Sessions ended at 45k to 128k tokens,
  so no sensible cap would have fired, and "fresh only at the cap" becomes "always carry", which is what grew one
  earlier run to 511k.
- **Trigger the harness's compaction (`/compact`).** It is a full model call over the whole context, takes tens of
  seconds, drops detail unpredictably, differs per harness, and the next task still pays for the summary on every step.
  Harnesses already compact on their own inside a long turn; that safety valve is enough.

So task-scoped sessions stay. The waste is at the phase end, and in each fresh task re-discovering what earlier tasks in
its phase did.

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
- Deviations, open issues, and next-phase notes are written by the worker that made the decisions, while its context is
  live.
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
notes for later tasks, and any correction to the design's approach or risks. The binary checks the notes exist and sends
the worker back once if they are missing, like a failed check. At phase end the binary writes the phase handoff note
itself: `Done` from the approved tasks, the forward-looking sections from the task notes, plus the touched files and run
log it already writes. Each fresh task worker gets the notes of earlier tasks in its phase as a short brief.

This beats handing off from the last worker's live session, the other option we weighed. That still adds a turn, its
inherited context costs 2x to 7x the tokens of a cold start, and it covers only the last task's decisions. Notes from
every task cost a few steps each and catch every decision when it is freshest. The trade-off is that no agent writes an
end-of-phase synthesis. The final reviewer and the next phase still read every note, and the binary writes the factual
parts. Effort is medium: the change crosses the worker prompt, the task approval rule, handoff assembly, the reviewer
and summary readers, and resume, but each piece follows an existing pattern.

## Consequences

A phase no longer ends with a fresh agent turn. Each worker writes `changes/<slug>/handoffs/notes/task-<n>.md` in the
same turn as its code, and the binary assembles `phase-<n>.md` from the approved tasks, their notes, the phase's files,
and the run log. Every fresh task session also starts with a short brief of the earlier tasks' notes in its phase.

What got easier:

- The decisions that a handoff needs, especially where the work left the design and why, are written while the worker
  still remembers them.
- A phase end costs no agent session, no re-read of the diff, and no repeated test run.
- The handoff is a pure function of files the binary already owns. A resume that stopped anywhere in the phase end
  rebuilds the same file, and a rebuild never stacks a second run log or reviewer check.
- Task notes are files a person can read and edit, not state. The handoff folder stays the one place that readers, the
  branch, and `done` look.

What got harder:

- Every task note is load-bearing. A thin note now goes straight into the handoff, with no phase-level agent to
  synthesize a better one.
- The handoff's quality depends on prompt wording that is hard to test. A worker can satisfy `CheckTaskNote` with one
  vague bullet.
- The gate now carries a special case for the notes folder. A check whose own command reads `handoffs/notes/` can still
  see notes that the input digest and the changed-file filter ignore, so its pass can look reusable across tasks when it
  is not.
- Anyone mapping a step to a worker session has to remember that `StepHandoff` has no session. The step and its events
  stay only so views can show it.

What we would revisit: whether a single oversized note should be truncated instead of dropped from the fresh-worker
brief, and whether a placeholder should be marked as one in the assembled handoff.

## Alternatives considered

- **Hand off from the last worker's live session.** Still one more turn, and the inherited context costs 2x to 7x a cold
  start in the sampled run. It also covers only the last task's decisions, while a phase's drift usually starts earlier.
- **Carry worker sessions across tasks until a token cap.** Carried context is re-read on every step, and sessions ended
  at 45k to 128k tokens, so no sensible cap would have fired. Consecutive tasks shared few files. "Fresh only at the
  cap" becomes "always carry", which is the path that grew an earlier run to 511k tokens.
- **Trigger harness compaction from the binary.** It is a full model call over the context, takes tens of seconds, drops
  detail unpredictably, and differs per harness. The next task still pays for the summary on every step.
- **Put notes in the checkpoint message or run state.** The handoff folder is already where readers, the branch, and
  `done` look. State is the binary's bookkeeping, not prose for people.
- **Count a missing note as a gate failure.** It would spend a verify failure, a repeat count, and the stop rules on
  something that is not a broken tree. The note now gets one cheap ask in the live session and then a placeholder.
- **Make all tasks append to one shared phase note.** A fix round rewrites its own task's note cleanly. A shared file
  invites one task editing another's decisions.

## Implementation notes

- The design's original risk was wrong. It accepted that notes would defeat check reuse for a check with no `paths`,
  because each task adds an untracked file. Final review changed that: the gate now leaves `handoffs/notes/` out of both
  the input digest and the changed-file filter, so a path-less check keeps its pass across tasks. The cost is the
  stale-pass case above. `docs/concepts/orchestrated-runs.md` describes the exclusion.
- The first plan had no placeholder for a missing phase fix note. A fix turn that wrote none would have left an empty
  `### Phase review fix` entry, so `endPhase` now writes a placeholder with a warning, the same shape as a task
  placeholder.
- A note's forward section that reads "None." was initially copied into the fresh-worker brief. The handoff and the
  brief now share `noteForwardSection`, which treats an empty section and "None." alike, so quiet tasks add nothing.
- The old worker rule "Do not reword a task. If the design is wrong, stop and say so." contradicted the new
  design-correction rule. It now stops only when a task is wrong or the design cannot work, and points stale design
  prose at the Task notes section.
- A crash after the binary saves `NoteAsked` resumes to the placeholder path, not a second ask. That favors never
  looping on a note, but it means one badly timed crash costs that task's note.
- Resume rules: a saved run with `Pending = "worker"` at the handoff clears the marker and assembles without a turn. A
  phase whose tasks predate notes assembles with the task text and an empty note. An old worker-written handoff is kept
  when the phase has no notes, and rebuilt when it does.
- Limits a maintainer will hit: `Docs: none` tasks get no note and show as "No worker turn."; a phase fix note is added
  once from the phase's last task checkpoint, so a future phase-level note needs its own marker; the assembled handoff
  and the brief depend on exact section headings, and `EarlierTasksBriefLimit` counts the rendered section including its
  heading.

## Follow-ups

- **Mark placeholders in the handoff.** Give `AssembleHandoff` a way to show that a task's `Done` is the binary's "The
  worker wrote no notes." instead of a real note, so a reviewer can tell a quiet task from a lost one.
- **Truncate an oversized brief.** When one note's forward sections exceed 6 KB, the brief drops every entry and the
  prompt gets no `## Earlier tasks in this phase`. Truncate the newest note instead of dropping the section.
- **Watch note quality in real runs.** Sample assembled handoffs and `Deviations` sections. If notes stay at one vague
  bullet, tighten the prompt to ask for a decision and its consequence rather than a task recap.
- **Settle a stale handoff agent on resume.** Clearing `Pending = "worker"` leaves the old live agent unsettled and its
  turn's usage unrecorded. Decide whether to settle it or drop its usage explicitly.
