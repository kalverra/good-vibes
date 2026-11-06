---
slug: herdr-board
status: designed
created: "2026-11-05"
depends_on:
    - herdr-runner-usage
effort: hard
---

# Kanban board for the running change

## Context

Inside the Herdr app, `implement` runs in a terminal in the middle of the window and prints a plain log: phase, task,
verify, and review lines. The good-vibes side panel carries the real picture, with phases, lanes, agents, and telemetry.
The middle of the screen, the biggest and most central space, holds the least useful view. It reads as a terminal
program running inside a native app, not as part of the app.

The data for a better view already exists. The binary knows every task in the design, which are done, which one each
lane is on, the round, the pending role, and each task's usage. The side panel shows that as counts and a progress bar,
and only one change at a time, because it is narrow. Nothing shows the run as work moving across a board, which is how
people already read progress in their ticket tools.

## Goals and non-goals

**Why now:** the panel and the Herdr runner are settled, and `herdr-runner-usage` makes per-task spend real. The middle
pane is the last piece of the app experience that still feels bolted on.

**Success looks like:**

- When a run starts in the Herdr app, a board for that run opens on its own and fills the run's tab. The run terminal
  stays alive one click away.
- The board has four columns: **To do**, **Working**, **Review**, and **Done**. Each task is a card with its text,
  phase, round, and usage. A card that waits on a person is marked so it stands out.
- Parallel lanes show as several cards moving at once. Phase reviews, handoffs, and the final gate show as their own
  cards when they run.
- Long designs stay readable: finished phases fold into one card each, and later phases wait as one card each until
  their turn.
- The board updates live and agrees with the panel, `watch`, and `status --json`, because the binary decides each card's
  column.
- Closing the board keeps it closed for that run. The panel can reopen it.

**Non-goals:**

- A board across several changes or projects. The board shows the one run it was opened for.
- Dragging cards. The run owns task order and state; the board only shows them.
- Replacing the side panel or the terminal dashboard used outside the app.
- Changing the multiplexer shape of Herdr, which has no mod panes.

## Decision

Add a board view to the good-vibes Herdr mod, beside the panel and the document viewer it already has. The panel opens
it next to the run terminal when a run starts, then zooms it so it takes the tab. That is the same pattern the panel
uses today to open a run's worktree space once and remember it. The app gives the binary no way to arrange panes, so the
mod has to own this step.

The board reads the same status feed as the panel, extended with each phase's tasks and each task's state. The binary
decides the state. To tell **Working** from **Review**, the run saves which kind of turn is in flight, worker or
reviewer, with its other position data. The board draws columns and folds; it does not work out progress itself. This
keeps one source of truth, which is the rule the panel already follows.

Task-state columns beat phase columns. A phase is a group of cards, not a stage of work, and four fixed columns read the
same on a two-phase change and a twenty-phase one. Phase stays visible as a label on each card and as the unit that
folds. A separate window or web page was rejected because it would leave the app. Drawing the board in the terminal was
rejected because a native view is the point. Effort is hard: it adds a new mod view with layout, live refresh, and pane
handling against an app API that moves between versions, plus new run state and feed fields.
