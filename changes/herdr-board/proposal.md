---
slug: herdr-board
status: implementing
created: "2026-11-05"
depends_on:
    - herdr-runner-usage
effort: hard
---

# Live pipeline board for the running change

## Context

Inside the Herdr app, `implement` runs in a terminal in the middle of the window and prints a plain log: phase, task,
verify, and review lines. The good-vibes side panel carries the real picture, with phases, lanes, agents, and telemetry.
The middle of the screen, the biggest and most central space, holds the least useful view. It reads as a terminal
program running inside a native app, not as part of the app.

The data for a better view already exists. The binary knows every task in the design, which are done, which one each
lane is on, the round, the pending role, and each task's usage. The side panel shows that as counts and a progress bar,
and only one change at a time, because it is narrow. Nothing gives the running change a full-screen stage that shows
where the run stands in the phase pipeline, what the active agents are doing right now, and how the active phase's tasks
are progressing.

## Goals and non-goals

**Why now:** the panel and the Herdr runner are settled, and `herdr-runner-usage` makes per-task spend real. The middle
pane is the last piece of the app experience that still feels bolted on.

**Success looks like:**

- When a run starts in the Herdr app, a board for that run opens on its own and fills the run's tab. The run terminal
  stays alive one click away.
- The board has three regions stacked top to bottom:
  1. **Phase pipeline** across the top: shows the run's phases in order, folding completed and queued runs of phases so
     long designs fit, and ending with the final gate.
  2. **Now Running stage** in the middle: full-width spotlight cards for active work—the current task, parallel lanes,
     phase reviews, handoffs, or the final gate—with round, verify/review state, spend, and buttons to peek or focus the
     live agent terminal. A card waiting on a person stands out clearly.
  3. **Phase task checklist** at the bottom: every task in the selected (or active) phase in design order, with its
     state (**To do**, **Working**, **Review**, **Done**), round, and usage.
- The board updates live and agrees with the panel, `watch`, and `status --json`, because the binary decides each task's
  and phase's state.
- Closing the board keeps it closed for that run. The panel can reopen it.

**Non-goals:**

- A board across several changes or projects. The board shows the one run it was opened for.
- Editing or reordering tasks from the board. The run owns task order and state; the board only shows them.
- Replacing the side panel or the terminal dashboard used outside the app.
- Changing the multiplexer shape of Herdr, which has no mod panes.

## Decision

```mermaid
flowchart LR
  subgraph Before["Before: plain log in run tab"]
    TermOld["Run tab: implement terminal log"]
    PanelOld["Side panel: phase counts & agents"]
  end
  subgraph After["After: live pipeline board in run tab"]
    PanelNew["Side panel"] -->|splits & zooms once| Board["Run tab: Pipeline + Live Stage board"]
    Board -->|Log button toggles| TermNew["Run terminal (in same tab)"]
    Board -->|Peek / Focus| AgentTerm["Live worker / reviewer terminals"]
  end
```

Add a pipeline board view to the good-vibes Herdr mod, beside the panel and the document viewer it already has. The
panel opens it next to the run terminal when a run starts, then zooms it so it takes the tab. That is the same pattern
the panel uses today to open a run's worktree space once and remember it. The app gives the binary no way to arrange
panes, so the mod has to own this step.

The board reads the same status feed as the panel, extended with each phase's tasks, each task's state, and phase-level
activity. The binary decides the state. To tell **Working** from **Review**, the run saves which kind of turn is in
flight, worker or reviewer, with its other position data. The board draws the pipeline, active stage, and task list; it
does not work out progress itself. This keeps one source of truth, which is the rule the panel already follows.

A pipeline + live stage layout beats a four-column Kanban board because a run executes one phase (or a small parallel
group) at a time: four equal-width columns leave **Working** and **Review** mostly empty, squeeze active cards into a
quarter of the screen, and scatter tasks out of design order. Giving active work a full-width stage and keeping the
phase's tasks in an ordered checklist below matches how `implement` actually runs. A separate window or web page was
rejected because it would leave the app. Effort is hard: it adds a new mod view with layout, live refresh, and pane
handling against an app API that moves between versions, plus new run state and feed fields.
