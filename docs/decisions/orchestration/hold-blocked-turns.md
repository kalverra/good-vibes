---
id: adr-hold-blocked-turns
title: Wait on a blocked turn instead of stopping the run
type: decision
summary: Sort run interruptions into wait, retry, and stop, so a block a person can clear in seconds holds the run instead of ending it.
area: orchestration
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/docs
    - internal/feed
    - internal/feed/testdata
    - internal/feed/testdata/project/changes/crashed-retry-change
    - internal/feed/testdata/project/changes/retrying-change
    - internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change
    - internal/feed/testdata/project/good-vibes-runs/20261102-120000-retrying-change
    - internal/feed/testdata/project/good-vibes-runs/20261102-130000-crashed-retry-change
    - internal/harness
    - internal/herdr
    - internal/herdr/mod
    - internal/implement
    - internal/orchestrate
    - internal/runner
    - internal/runview
    - internal/tui
    - internal/watch
related:
    - architecture
    - commands
    - config
    - configuration
    - glossary
    - herdr
    - implement-sessions
    - living-docs
    - orchestrated-runs
    - run-state
closed: "2026-12-05"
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

## Overview

```mermaid
flowchart TD
  T[worker or reviewer turn] --> O{interruption}
  O -->|hosted agent blocked in its pane| H[hold: blocked]
  O -->|hosted agent wrote a request file| Q[hold: question]
  O -->|each_turn pre-check failed| P[hold: pre-check]
  O -->|transient harness error| R[retry with doubling backoff]
  O -->|headless request, guard stop, spent budget, or timeout| S[stop run]
  H & Q & P --> W[run stays running<br/>cursor saves hold, blocker, pending]
  W --> V[status, watch, dashboard, report,<br/>feed, and Herdr panel show the wait<br/>with a deadline and no Resume]
  V --> N[one notification per hold]
  W -->|dialog answered, question answered,<br/>or checks pass| T2[same turn settles once]
  W -->|wait deadline, run deadline, or halt| S
  R -->|tries left| T
  R -->|tries spent| S
  S --> X[resume settles the saved markers]
```

Each interruption is classified by code as hold, retry, or stop. A hold keeps the process and the run lock, saves the
same `Pending` and `Blocker` a stop saves, and settles the same turn when the cause clears. A retry pauses, reuses the
failed session, and spends no verify, round, or no-change budget. Anything that cannot be cleared in place stops at
once, with the resume path unchanged.

## Consequences

- **Easier:** a permission dialog, a question, or a failed per-turn pre-check no longer ends a run. A person answers
  where the agent is, and the run continues without a resume.
- **Easier:** a parallel group keeps its siblings working while one lane waits; only a stop still halts the group.
- **Easier:** transient rate limits and dropped connections recover on their own within a bounded budget.
- **Easier:** every surface words the wait from one read model, so a person sees the blocker, the waited time, the
  deadline, and the next step in the same terms everywhere.
- **Harder:** a hold keeps the run lock and worktree for up to `implement.wait.timeout`, so a long default holds
  resources that a stop would release.
- **Harder:** the Turn module now carries settle rules, prompt-once invariants, parallel lane coordination, and
  persisted markers at once. A small mistake in that path can double a prompt or hang a run.
- **Revisit:** the panel duplicates hold wording in JavaScript instead of consuming one shared string, which invites
  drift between the terminal views and the Herdr banner.

## Alternatives considered

- **Hold inside the runner.** Rejected because the runner would wait without touching the run record, so views would
  show a running turn rather than a person needed, and a group halt could not end the wait.
- **Re-prompt after a hold clears.** Rejected because a prompted turn would be sent twice. Re-running through
  `ResumePending` reuses the one path that already settles a turn exactly once.
- **Retry every failure.** Rejected because a real failure would spend the full try budget before stopping and could
  hide a persistent error. Patterns keep retries to errors the harness calls temporary.
- **Add a `waiting` run status.** Rejected because every view, the feed, the lock, and resume key on `running` and
  `stopped`. A hold record adds the detail without a third status every reader must learn.
- **Wait forever.** Rejected because a run left alone would hold its lock and worktree indefinitely.
- **Auto-resume after a stop.** Rejected because a status change cannot prove a person answered the prompt. It is also
  unnecessary here: the run never stops, so there is nothing to resume.
- **A longer stop message.** Rejected because it leaves the restart cost in place.

## Implementation notes

- The design drew a separate batch path for reviewers, but every blocked reviewer already passed through `holdBlocked`.
  The shipped loop dispatches on the block each re-run leaves, so a cleared dialog whose resumed turn asks a question
  becomes a `question` hold under the first hold's start and deadline.
- The design's `Answered` combined waiting and settling. The shipped holder splits them into `AnswerStarted` and
  `answerTurn`, so the answer turn settles under the run context rather than the hold deadline. A person's answer is
  therefore not cut off when the hold expires, and an answered turn is not bounded by `implement.call_timeout`.
- A retry saves no blocker, so the feed could not carry it on a blocker alone. The feed gained a run-level `hold`, and
  `resolveHold` prefers a live hold that needs a person over a retry, so an earlier retry never hides a later dialog or
  pairs a lane's blocker with another lane's wait.
- A blocked reviewer batch stops at its first expired hold instead of waiting out every blocked reviewer. The remaining
  blocked results settle into that stop, so the batch spends one timeout and the saved markers keep naming the first
  reviewer. Waiting each hold could risk re-sending a prompt on resume.
- Retry matching reads only the current try's transcript, after the last `--- retry n/m ---` marker, and strips the
  transcript path from the error text so a run id containing `429` cannot trigger a retry. The matched pattern is not
  saved, so the heading reads `transient failure · retry 2/3` rather than naming the pattern.
- A pre-check heading takes the failing check's name from the readiness report and falls back to `pre-check failed` when
  the report has no parseable name.
- The role duration recorded for an answered turn includes the time a person spent typing, and the answer turn opens the
  turn log with truncation, so the question turn's pane transcript is replaced. The question itself remains on the saved
  blocker.
- A crash during a retry pause leaves the `retry` hold in the record, but resume clears holds on load and the try count
  is not persisted, so the turn restarts from its first try.
- Pane dialogs and questions are covered by fake holders and panel scenarios. A real Herdr dialog still deserves a
  manual pass on both desktop and multiplexer.

## Follow-ups

- Save the matched retry pattern on `Hold` so the heading can say which transient error fired and lead with the cause
  instead of the generic `transient failure` wording.
- Persist retry progress across a crash, either by keeping the try count through resume or by treating a saved `retry`
  hold as the next try's starting point.
- Record an answered turn's role duration without the time a person spent answering, and keep or link the question
  turn's transcript instead of truncating it on the answer turn.
- Give the Herdr panel one shared source for hold wording, or add a test that its phrases stay equal to the `runview`
  headings, so the two cannot drift.
- Run the manual Herdr pass for a real permission dialog, an unanswered timeout, and a hosted reviewer question, and
  record any pane behavior the fakes miss.

## Docs checked

- docs/concepts/configuration.md — still true: the diff adds `implement.wait` and `implement.retry` keys and their
  validation, but the layer order, env naming, and profile merge rules this doc owns are unchanged; the new keys are
  documented in docs/reference/config.md, which the change updated. (docs:claude@claude-opus-5-5)
- docs/concepts/implement-sessions.md — still true: precheck.go only exports the failure type (`PreCheckError`) and
  prints the same report, so a session's pre-check behavior is unchanged; harness.go adds the `Holder` interface and
  rewords `Blocked`, which only affect orchestrated runs and are covered in the updated
  docs/concepts/orchestrated-runs.md. Nothing in the adapter, folder-access, or discovery sections changed.
  (docs:claude@claude-opus-5-5)
- docs/concepts/living-docs.md — still true: docs_test.go swaps one `assert` for `require` with no behavior change.
  (docs:claude@claude-opus-5-5)
