---
slug: implement-blockers
status: implementing
created: "2026-11-24"
accepted_by:
    - adam
accepted_at: "2026-11-24T15:48:09Z"
depends_on:
    - lane-recorder
amends:
    - architecture
complexity: high
risk: high
---

# Make blocked runs easy to clear

## Context

A `deep-lens` run stopped after 11 seconds with 0 of 4 tasks done and no checkpoints when its worker hit the focus gate.
The stop message asked the person to find the worker pane, answer it, and run a long resume command.

The recovery pieces exist, but they are separate. The harness reports `blocked`; the orchestrator stops the run; Herdr
can raise a notification and highlight the agent; the person then has to interpret the stop, reach the right pane, clear
it, and resume. The terminal flow falls back to copying a command. An agent also has no shared way to raise a question
with its context and a requested remedy, so the person often has to reconstruct the problem from the pane.

```mermaid
flowchart LR
  AGENT[agent needs a person] --> STOP[whole run stops]
  STOP --> NOTICE[notification or stop text]
  NOTICE --> FIND[person finds the agent]
  FIND --> CLEAR[person clears the blocker]
  CLEAR --> RESUME[person finds and runs resume]
```

## Goals and non-goals

An unavoidable interruption should become a short, guided exchange instead of a search through panes and commands.

Success looks like this:

- Harness-detected blocks and explicit agent questions use one blocker flow. The request carries the change, run, phase,
  task, role, question or reason, and the next action when the agent can supply one.
- A notification takes the person straight to the blocked agent where the host supports it, and offers resume from the
  same recovery surface. No pane hunt or copied resume command.
- The blocker and its remedy are visible in the dashboard, status output, and Herdr surfaces, not only in the agent's
  transcript.
- Resume keeps the current exactly-once prompt rule: an in-flight turn settles, and an unsubmitted prompt is sent once.
- Desktop Herdr, multiplexer Herdr, and plain terminal output share the same blocker information and recovery rules,
  even though their navigation controls differ.
- Parallel lanes identify the exact blocked role and preserve the first stop reason.

Non-goals:

- Preventing known environment failures before a run. That is `implement-prechecks`.
- Auto-answering agent questions, auto-approving permissions, automatically resuming, or bypassing a focus gate.
- Building a new external notification service or making Herdr mandatory.
- Changing task, review, checkpoint, landing, or verification behavior beyond blocker recovery.

## Decision

### Before

```mermaid
flowchart LR
  AGENT[worker or reviewer] -->|question or permission| STOP[run stops]
  STOP --> NOTICE[notification names a pane]
  NOTICE --> PERSON[person finds, answers,<br/>then separately resumes]
```

### After

```mermaid
flowchart LR
  AGENT[worker or reviewer] -->|explicit question or blocker NEW| BLOCK[shared blocker request NEW]
  RUN[run loop] -->|harness reports blocked| BLOCK
  BLOCK --> NOTICE[notification with context<br/>and next action]
  NOTICE -->|open agent| PERSON[person]
  PERSON -->|clear, then resume here| RESUME[existing exactly-once resume]
  RESUME --> RUN
  classDef new stroke-width:3px
  class BLOCK new
```

Add one blocker path through orchestration for both a harness-reported block and an agent's explicit request for help.
The run record and resume rules remain the source of truth. Existing Herdr and terminal surfaces render that same
request with direct open and resume actions where possible, rather than each inventing its own recovery flow.

This beats a Herdr-only fix because the blocker and its state belong to the run, not to one display. It beats better
stop text alone because the person still has to find the agent and reconstruct the next command. It beats automatic
answers or automatic resume, which could hide a denied gate or submit a prompt twice.

Complexity is high: the worker must coordinate several harness and runner paths, parallel lanes, persisted blocker
state, notifications, and resume without losing the exactly-once prompt invariant. Risk is high: a mistake can lose or
duplicate a live turn or misreport a blocker across persistent run state and external Herdr behavior; unit and
integration tests cover much of the run logic, but notification and pane behavior still need manual verification.

This amends `architecture` because orchestration gains blocker-coordination responsibility, and the Herdr integration
gains a shared recovery flow rather than only reporting progress.
