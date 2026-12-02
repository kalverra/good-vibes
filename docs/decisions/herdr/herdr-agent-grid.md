---
id: adr-herdr-agent-grid
title: Show run agents in a steady grid, without the wall
type: decision
summary: Show every run agent in a fixed slot in a small grid, keep placeholder terminals in the tab so a swap never closes it, and let the run terminal draw the dashboard.
area: herdr
closed: "2026-11-13"
---

# Show run agents in a steady grid, without the wall

## Context

Inside the Herdr desktop app, `implement` opens a **wall**: a space and tab at the run worktree. Its first pane runs
`good-vibes watch`. Every worker and reviewer then joins the tab as a new pane. Two things are wrong with this.

**The watch pane duplicates the TUI.** The run's own terminal already has a dashboard that shows phase, task, checks,
and reviews. In the app we turn it off and show a short plain log, because the watch pane draws the same view. The
result is two screens for one run, and the one in the wall is the weaker one. It also costs a pane of space that agents
could use.

**Agent panes keep shrinking.** Herdr appends each new pane on the right at equal width. A run has a worker and several
reviewers, and every fresh session adds a pane (a warm spare adds one more while it waits). After three or four, each
pane is a thin strip. The point of the wall is to glance at what agents are doing. A strip too narrow to read does not
do that.

```mermaid
flowchart LR
  Run[Run terminal<br/>plain log] -.->|starts| Wall
  subgraph Wall[Wall tab]
    Watch[watch pane<br/>duplicate view]
    W[worker]
    R1[reviewer]
    R2[reviewer]
    R3[spare]
  end
  Watch --- W --- R1 --- R2 --- R3
```

Every pane is a column. Five columns on a laptop screen is about 40 characters each.

## Goals and non-goals

**Why now:** the Herdr runner is how people watch `implement` in the app. Fixing the view makes it worth using. It
should come before more runner features pile onto the wall.

**Success looks like:**

- The run terminal shows the full TUI dashboard in the app, as it does outside Herdr. There is one live run view.
- The agents' tab holds only agents. No watch pane.
- Agent panes stay readable at any point in a run. A replaced agent takes the place of the one it replaces, so the
  layout does not drift as sessions turn over.
- A run that is waiting on a replacement agent does not lose its tab or space.

**Non-goals:**

- Changing how agents run, how they are named, or how the panel joins them to roles.
- Rebuilding the panel or its worktree-space handling.
- Removing the `watch` command. It still works on its own for any run, outside the wall.
- Fixing the multiplexer's layout. It has its own `herdr_split` setting and no wall.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BT[Run terminal<br/>plain log]
    subgraph BW[Wall tab]
      BWatch[watch pane]
      BA[agents appended<br/>as columns]
    end
  end

  subgraph After
    AT[Run terminal<br/>full TUI dashboard]:::new
    subgraph AG[Agents tab]
      AS[Agents in fixed slots,<br/>a grid]:::new
    end
  end

  classDef new stroke-width:3px
```

Three moves:

1. **Drop the watch pane.** The app uses the same display choice as any other terminal, so the dashboard runs in the
   main terminal. The "agents are in the worktree space" note goes away with it.
2. **Place agents ourselves.** Today Herdr decides where each pane goes. Good-vibes will decide instead: roles get slots
   in a small grid (at most two columns, rows as needed), and a fresh session takes the slot of the agent it replaces.
   The design picks the exact Herdr calls that do this.
3. **Hold the tab open another way.** The watch pane's one useful job is keeping the tab alive while an agent is
   swapped. The new agent must start before the old one stops, or something else must keep the tab alive. The design
   chooses which.

**Why this way.** The obvious alternative is to keep the wall and tweak how panes split. That leaves the duplicate view
in place and still hands layout to Herdr's append rule. Another is to put the dashboard inside the wall as a pane. That
keeps the redundancy and the lost space. Moving the one run view to the run terminal and giving agents the whole tab
fixes both complaints, and removes a moving part instead of adding one.

**Why `medium`.** The change crosses the display choice, the run's agent lifecycle, and Herdr's placement behavior, so
the implementer holds several seams in context. The state is small and the invariants are clear: a slot per role and a
tab that outlives a swap. It needs care, not frontier-level reasoning.

## Consequences

Easier:

- One live view. The desktop app draws the same dashboard as any other terminal, and the wall tab holds only agents, so
  agents get the whole tab.
- Agent panes stop shrinking. Each role owns a fixed slot, and a replacement or adopted spare is shown in the slot of
  the agent it replaces.
- Placeholder terminals keep the space and tab alive across a stop-then-start, including a swap with no warm spare.
- Parallel lanes and dropped roles return their slots, so later phases and the final gate find free space instead of
  inheriting dead panes.
- A closed pane or missing `herdr-app` no longer fails the run. `Show` rebuilds a dead slot while a live one remains, or
  disables the grid and continues with plain sub-agents.
- The panel ignores placeholders through their `gv.role=slot` label, and the feed, docs, and run record share one `wall`
  shape.

Harder:

- `terminal.show` moves focus to the target space, tab, and pane, so an agent change can pull a person away from the run
  terminal. That is the price of a fixed layout: Herdr cannot retile or reorder a split tree.
- The layout needs `herdr-app` at runtime and a placeholder program that never exits. A placeholder that dies closes its
  pane, and the recovery path is the only cover.
- `shape(n)` caps a row at two columns because three same-direction splits halve. Five or six roles take three rows, and
  a role beyond the planned grid grows the last slot with a `down` split that can get thin.
- Slots are sized up front from the roster and the widest parallel group, capped at 6. A wider roster degrades rather
  than rebuilding the grid.
- Resume has no memory of what the previous process hosted, so it re-shows each live agent once and cannot retire roles
  it did not resolve itself.
- A retired role's pane stays open showing its numbered placeholder until the person closes the tab or space.

Revisit the focus stealing first. If `herdr-app` ever offers a way to show a terminal without changing focus,
`Grid.Show` is the one place to use it.

## Alternatives considered

- **Keep the wall and rebalance the panes.** Rejected: Herdr has no equalize action, and `pane.swap` moves panes without
  changing the split tree, so sizes drift again.
- **Split a target pane for every new agent, with no placeholders.** Rejected: it shapes the grid, but the free slot
  must be rediscovered after each close and nothing holds the tab open during a swap. The design kept it as the fallback
  if `terminal.show` misbehaved.
- **Give the dashboard a pane in the wall.** Rejected: it keeps the duplicate view and costs the agents a pane, which is
  exactly what the change set out to remove.
- **Do the layout in the panel mod.** Rejected: the panel is optional, the runner works without it, and the binary needs
  to control when a layout change happens relative to a turn.

## Implementation notes

- The hand check changed two parts of the plan. Three same-direction splits halve, so `shape(n)` caps at two columns
  instead of using three-column rows. `pane.split` also returns `{"pane", "terminal"}` directly, so `herdr-app ls` is
  only needed to read back slot 0's pane id after `hc run`.
- `placeHost.place` takes the terminal address rather than the agent name, because both call sites already hold it. That
  avoids an extra `hc get` on every placement.
- Closed-slot recovery probes `herdr-app ls` once instead of calling `hc get` per placeholder, and a `liveNeighbor`
  fallback handles a closed slot 0 when a later slot is still live.
- `Runner.Retire` takes a context so the stop honors cancellation. `Runner` records each role's base and alternate name
  at `WrapWith` time, so a shrink from three reviewers to one still stops the exact old names.
- Warm spares stay unplaced until adoption. A placement failure warns once and never stops the run. `OpenWall` does fail
  immediately when `herdr-app` is missing, because no slot can exist without it.
- The watch pane, `wallWatchArgv`, `Options.WatchCommand`, `watchCommand`, the panel pointer, and `feed.Wall.terminal`
  are gone. The feed version is 7.

## Follow-ups

- Keep the run terminal focused: find or request a `herdr-app` action that shows a terminal without changing focus, and
  use it in `Grid.Show`.
- Run the design's verification steps 2–9 end to end in the real app: a four-role run, a stop-then-start swap, parallel
  lanes, shrinking lineups, resume, a closed pane, a closed tab, and no `herdr-app` on `PATH`. Only the placement
  primitives in step 1 were checked by hand.
- Decide what happens when a run's lineup is wider than the six-slot cap. Today it grows the last slot with a narrow
  split; rebuilding the grid or raising the cap may read better.
