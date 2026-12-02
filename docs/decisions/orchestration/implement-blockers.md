---
id: adr-implement-blockers
title: Make blocked runs easy to clear
type: decision
summary: '### Before ### After Add one blocker path through orchestration for both a harness-reported block and an agent''s explicit request for help.'
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/cli
    - internal/feed
    - internal/feed/testdata
    - internal/feed/testdata/project/good-vibes-runs/20261102-090000-stopped-change
    - internal/harness
    - internal/herdr
    - internal/herdr/mod
    - internal/orchestrate
    - internal/runview
    - internal/tui
    - internal/watch
related:
    - architecture
    - commands
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
area: orchestration
closed: "2026-11-25"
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

## Overview

```mermaid
flowchart LR
  subgraph before["Before"]
    A1[worker or reviewer blocked] --> A2[run stops with free-form stop text]
    A2 --> A3[person hunts for the agent pane]
    A3 --> A4[person copies and runs a resume command]
  end
  subgraph after["After"]
    B1[explicit request file<br/>or harness-reported block] --> B2[Blocker saved beside Pending]
    B2 --> B3[runview resolves one blocker]
    B3 --> B4[status, report, watch, dashboard, feed, Herdr banner]
    B4 -->|Open| B5[exact agent pane<br/>or peek at a sub-agent]
    B4 -->|Resume| B6[existing exactly-once resume]
  end
```

## Consequences

- **Easier:** a blocked run becomes a short guided exchange. The question, remedy, role, and exact agent appear wherever
  the person looks, and the Herdr banner carries both **Open** and **Resume**.
- **Easier:** agents can raise a question with structured context from any turn, because the request protocol is added
  once at transport rather than to each template.
- **Easier:** parallel blockers name the exact lane-qualified role, and every view shares one set of runview helpers, so
  status, watch, report, and dashboard wording cannot drift.
- **Harder:** every turn's prompt now carries the blocker-request section, which spends prompt budget on all runs,
  blocked or not.
- **Harder:** the Herdr panel's recovery flow is the single extension point, and its mod check needs `node` and
  `herdr-app` on `PATH` instead of skipping.
- **Revisit:** the crash window between consuming a request file and saving the blocker, and the resume command that
  still opens the start screen first.

## Alternatives considered

- **Parse the agent transcript for a question.** Rejected because agent prose has no stable shape; a parser would invent
  questions from ordinary output. A small per-turn file works for every harness.
- **Add a CLI for agents to write blockers.** Rejected because agents would need the main project directory and run
  identity, and a concurrent write could race the run's save lock. A file inside the lane worktree needs neither.
- **Extend `Pending` into a struct.** Rejected because it mixes prompt replay with display data and makes the
  exactly-once rule harder to preserve. Separate fields keep both meanings visible.
- **Fix Herdr stop text alone, or let each view infer the role from it.** Rejected because the person still hunts for
  the pane and copies a command, and every new view would re-parse stop text.
- **Auto-resume when blocked status clears.** Rejected because a status transition cannot prove a person answered the
  question or approved the permission. Resume stays explicit.

## Implementation notes

- The design named "the run-state reference", but no such doc existed. The implementation added
  `docs/reference/run-state.md` and linked it from the command reference, rather than growing `commands.md` past its
  budget. The concept doc now points there instead of restating the protocol.
- Blocker guidance is appended at transport by `callHarness`, not written into the role template. Saved
  `<turn>.prompt.md` archives keep the template, and tests compare the template and the sent prompt separately.
- A stale request file is removed before each turn as well as consumed on read, so a resumed attempt cannot apply an
  earlier file the harness failed to overwrite.
- The panel's fallback action changed from **Peek** to **Open**, which shows a native pane and peeks only when the agent
  has none. Its mod check now requires `node` and `herdr-app` on `PATH`; it no longer skips when they are absent.
- The documented crash window remains: a process death after consuming a request and before saving the blocker leaves
  only the generic hosted block. The question survives in the transcript when the agent printed it.
- The manual pass could not click the rendered buttons because macOS `osascript` has no assistive access to Herdr. It
  used Herdr's API and the mod driver instead. A hosted blocked pane with the prompt still in flight was covered by
  orchestrate tests, not by a second manual run.
- **Resume** preserves the existing feed command, which lacks `--no-pick`, so it opens the start screen before
  continuing. That is prior behavior, not a regression.

## Follow-ups

- **Close the request-consumption crash window.** Save the blocker before consuming the request, or add a durable
  per-turn inbox that survives a process death between read and save. A proposal can scope a small on-disk handoff with
  tests for a crash between the two writes.
- **Add `--no-pick` to the feed's resume command.** A stopped-run **Resume** currently lands on the start screen first.
  A proposal can change the feed command and pin it in feed, panel, and status tests.
- **Repeat the manual hosted recovery pass for an in-flight blocked pane.** Use a hosted worker that sets `Pending` with
  its prompt still running, then verify **Open**, answer, and **Resume** settle the same turn without sending a second
  prompt.
- **Restore headroom in the architecture's cross-cutting prose budget.** The Herdr amendment filled the section exactly;
  a proposal can trim or split an existing line before the next cross-cutting change.

## Docs checked

- docs/concepts/implement-sessions.md — still true: it describes the start screen and session setup, and never mentions
  `harness.Result` fields or blocked handling, so the additive `BlockRequest` field does not contradict it.
  (claude@claude-opus-5-5)
