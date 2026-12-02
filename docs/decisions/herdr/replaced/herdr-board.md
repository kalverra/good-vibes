---
id: adr-herdr-board
title: Live pipeline board for the running change
type: decision
summary: Add a live pipeline board to the Herdr mod that shows the running change's phases, active work, and task checklist.
area: herdr
closed: "2026-11-07"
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

## Consequences

- A running change now owns the middle of the Herdr window. The board opens on its own, fills the run's tab, and shows
  the phase pipeline, the work in flight, and the selected phase's tasks in design order. **Log** puts the terminal one
  click away.
- The binary decides state for the board, the panel, `watch`, and `status --json` from one run record. The run now saves
  which kind of turn is in flight, the feed is version 4, and the board never works out progress itself.
- What got harder: the mod carries about a thousand more lines, with the board's formatting helpers copied from the
  panel; run state takes one extra small save per turn; and auto-open depends on pane APIs that move between app
  versions. When they move, the board opens unzoomed, opens as a tab, or does not open, and the run is unaffected.
- We would revisit the manual app pass first. It is the only verification that did not run, so the split, zoom, peek,
  focus, tab fallback, and space switching are still promises rather than observed behavior.

## Alternatives considered

- **A four-column Kanban board.** Rejected. A run has only one to three tasks active at once, so the working and review
  columns would sit mostly empty while active work was squeezed into a quarter of the width and tasks were scattered out
  of design order. A full-width stage over an ordered checklist matches how `implement` actually runs.
- **Working out task and activity state in the mod.** Rejected. It splits the single source of truth the panel, `watch`,
  and `status --json` already share. The binary saves the turn kind instead, and the mod only draws.
- **Letting the binary open the pane.** Rejected. The app exposes no pane or layout command to `hc`, so the mod has to
  own auto-open, as it already does for worktree spaces.
- **Opening the board as its own tab.** Rejected. A separate tab hides the run's tab status and splits the terminal away
  from the board. Splitting the terminal's pane and zooming the new board keeps both in one tab.
- **A separate window or web page.** Rejected. It would leave the app, which is the problem the change set out to fix.
- **Expanding a folded pipeline segment into several phases at once.** Rejected. Cycling one phase at a time keeps the
  checklist readable and matches the one-active-phase shape of a run.

## Implementation notes

- The design's mod check was wrong. `internal/herdr/mod` has `jsconfig.json`, not `tsconfig.json`, and the app-generated
  type files are not resolvable from the repository, so `tsc -p internal/herdr/mod` cannot run there. Neither that check
  nor the eight manual steps under Verification ran. All Go checks, lint, and `docs lint` are green, so the manual app
  pass is the one open verification gap.
- The design said the step is saved before every harness turn. A parallel reviewer batch instead saves its shared step
  once before its goroutines start, and every step write holds the run lock. Saving from each reviewer raced with the
  others' usage writes; this was a real data race the new state exposed.
- Auto-open writes its shared record before it splits, the same way worktree spaces do, so a second panel does not open
  a duplicate. The cost is that a split the app rejects is not retried for that run; the panel's **Board** button still
  opens it.
- Auto-open only starts a board for a `running` run that has a terminal, and only from the project the panel currently
  follows. Stopped, blocked, and finished runs get a board only from **Board**, and a closed board stays closed for its
  run. A run terminal shown by a layout block, with no pane, falls back to a `gv <slug> board` tab; **Log** then focuses
  the terminal instead of toggling back.
- The panel's **Board** button opens through a different path than auto-open and does not update the shared record, so a
  board reopened that way is not zoomed and closing it does not change what auto-open remembers.
- After a binary or app upgrade, `good-vibes herdr setup` must run again to install `boards.js`. An older installed mod
  has no auto-open.
- Known display edges: a combined group verify can leave the stage saying "Waiting for the next turn"; `integrate`
  activity is attached to the group's first phase rather than its last; and a stage card with no matching agent terminal
  shows no **Peek**, though the blocked `needs you` control still appears.

## Follow-ups

- Run the in-app verification pass from the design (items 1–8) against a real Herdr app, and fix whatever it finds.
  Until then the board's pane behavior is untested outside unit checks.
- Extract the formatting helpers the board copied from the panel—`footer`, `pill`, `effortChip`, `runStatus`,
  `formatTokens`, and the rest—into one shared mod module and import it from both views, so a formatting fix cannot
  diverge.
- Export one board-props helper and use it from both the panel's open action and auto-open, so the
  `{ board: { project, slug, run } }` seam changes in one place.
- Treat a run-level verify during a parallel group as group work in `runview`, or name the wait in the stage's idle
  text.
- Give phase activity a group or lane identity, or resolve `integrate` to the group's last phase, so the task checklist
  selection and the stage's Peek target the phase that is actually landing.
- Make the board's `needs you` control match the panel's action or align the guide's wording, which currently says it
  works "the same way as the panel's agent pills", and qualify the **Log** toggle promise for the no-pane fallback.
- Drop `"blocked": false` from the `status --json` task example in `docs/reference/commands.md`, since the field is
  omitted when false, so the sample matches the wire shape.
- Make the panel's **Board** button update the shared record, so reopened boards zoom consistently and closing them is
  remembered.
- Make `good-vibes done` skip a leading fenced block when it lifts the proposal's Decision into the ADR summary. This
  change's mermaid diagram landed in the summary verbatim and had to be replaced by hand.
