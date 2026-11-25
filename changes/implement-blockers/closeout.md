# Close-out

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
