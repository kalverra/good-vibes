---
slug: herdr-agent-grid
status: implementing
created: "2026-11-13"
effort: medium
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
