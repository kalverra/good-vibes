---
slug: hold-blocked-turns
status: implementing
created: "2026-12-02"
summary: Sort run interruptions into wait, retry, and stop, so a block a person can clear in seconds holds the run instead of ending it.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-02T16:56:13Z"
area: orchestration
amends:
    - architecture
complexity: high
risk: high
---

# Wait on a blocked turn instead of stopping the run

## Context

Any interruption ends an orchestrated run. A hosted agent that raises a permission dialog, a harness that reports
`blocked`, a per-turn pre-check that fails, and a transient harness error all stop the run the same way a spent budget
does. The person then clears the cause and runs resume, which starts a new orchestrator, reloads the run, and settles
the pending turn.

Most of these blocks take seconds to clear. On 2026-12-02 the `harness-folder-access` run stopped in phase 1 when its
worker pane asked "Access external directory `.good-vibes/runs/...`?" while the orchestrator was settling the turn.
Herdr reported `blocked`, the orchestrator saved a blocker with no question, and the process exited. The answer was one
keypress, but nothing was watching the pane any more, so the person had to answer it, find the run, and resume.

`implement-blockers` made a stop easy to read and resume, and `harness-folder-access` removes this one dialog. Neither
changes the shape: every block still costs a full stop and restart, and in a parallel group it halts every sibling lane
too.

```mermaid
flowchart LR
  BLOCK[pane dialog, failed pre-check,<br/>or harness error] --> STOP[run stops,<br/>orchestrator exits]
  STOP --> PERSON[person clears it in seconds]
  PERSON --> RESUME[person finds and runs resume]
  RESUME --> RELOAD[new orchestrator reloads<br/>and settles the turn]
  classDef hurt stroke-width:3px,stroke-dasharray:4 4
  STOP:::hurt
```

## Goals and non-goals

**Why now:** runs are meant to work hands-off, and runs now use hosted panes by default. A dialog in a pane is the most
common interruption, and it is also the one a person can answer without the run ever leaving.

**Success looks like:**

- Each interruption falls into one of three classes, decided by code, not by the agent:
  - **Wait**: a person can clear it where it is. A hosted agent blocked on a dialog or question in a live pane, or a
    per-turn pre-check that fails with a remedy. The run keeps its process, shows the blocker, and continues once the
    cause clears.
  - **Retry**: the harness reports a transient error, such as a rate limit or a dropped connection. The run tries the
    same turn again after a short backoff, a bounded number of times.
  - **Stop**: no live session to answer, or no chance a wait helps. A guard stop, a spent budget, repeated identical
    failures, a headless turn's blocker request, or the whole-run limit. These stop at once, as today.
- A wait or retry that runs past its limit stops the run exactly as today, with the same blocker and resume command.
- While a lane waits, the person sees it everywhere a stop shows today (dashboard, `status`, `watch`, the Herdr panel),
  with the blocker, how long it has waited, and when it will give up. **Open** still goes to the agent, and the person
  can stop the run instead of waiting.
- One notification per block, not one per poll.
- In a parallel group, a waiting lane does not halt its siblings. They keep working, and the run stops only if the wait
  ends in a stop.
- The exactly-once prompt rule holds: a cleared block settles the same turn and never sends its prompt again.
- Limits are config, with defaults that suit a person nearby: minutes for a wait, a few tries for a retry.

**Non-goals:**

- Answering questions, approving permissions, or passing a focus gate for the person. The run only waits; the person
  still decides.
- A new answer channel for headless turns. A headless agent that asks a question has already exited, so it still stops.
- Removing the sources of blocks. `harness-folder-access` and `implement-prechecks` own that.
- Surviving an orchestrator crash. A process that dies while waiting leaves a stop that resume handles as today.
- Changing budgets, review, verify, or the stop reasons in the stop class.

## Decision

### Before

```mermaid
flowchart LR
  TURN[worker or reviewer turn] -->|any interruption| STOP[stop run]
  STOP --> RESUME[person resumes]
  RESUME --> TURN
```

### After

```mermaid
flowchart LR
  TURN[worker or reviewer turn] -->|interruption| CLASS{classify NEW}
  CLASS -->|live pane or pre-check remedy| WAIT[wait and watch NEW]
  CLASS -->|transient harness error| RETRY[retry with backoff NEW]
  CLASS -->|no live session, guard, budget| STOP[stop run]
  WAIT -->|cleared| TURN
  RETRY -->|next try| TURN
  WAIT -->|limit reached| STOP
  RETRY -->|tries spent| STOP
  WAIT -.->|blocker, time left| VIEWS[dashboard, status, watch, panel]
  classDef new stroke-width:3px
  class CLASS,WAIT,RETRY new
```

The run loop classifies each interruption and handles it in place when a person or a short pause can clear it. A wait
keeps watching the same agent and settles the same turn once the agent stops reporting `blocked`, or re-runs the failed
pre-check until it passes. The saved blocker and pending marker are written before the wait starts, so a timeout or a
crash leaves the same record a stop leaves today.

`implement-blockers` rejected auto-resume after a stop, because a status change cannot prove a person answered. This is
different: the run never stops, so nothing resumes. A person who answers in the pane lets the agent's own turn finish,
and a denied permission ends the turn like any other, whose result still goes through verify and review. Waiting forever
was rejected because a run left alone would hold its lock and worktree indefinitely. A longer stop message alone was
rejected because the restart cost stays.

Complexity is high: the worker must hold the runner's settle rules, the exactly-once prompt invariant, parallel lane
coordination, and persisted blocker state at once, and a surface fix can easily double-send a prompt. Risk is high: a
mistake can hang a run, duplicate a live turn, or misreport a lane across persistent run state and external Herdr
behavior; unit tests cover the classification and timers, but pane dialogs still need a manual pass.

This amends `architecture` because orchestration's blocker responsibility changes from "save and stop" to "classify,
wait, or stop", and the Herdr integration section shows a stop as the only way a blocker reaches the panel.
