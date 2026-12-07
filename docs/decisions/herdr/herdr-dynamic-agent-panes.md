---
id: adr-herdr-dynamic-agent-panes
title: Dynamically open and close Herdr agent panes as agents activate
type: decision
summary: Open native Herdr agent panes to the right of the run terminal only while agents are actively running, and close them when agents deactivate instead of keeping blank placeholder slots open.
area: herdr
touched:
    - internal/orchestrate
    - internal/runner
related:
    - herdr
replaces:
    - adr-herdr-agent-grid
closed: "2026-12-07"
---

# Dynamically open and close Herdr agent panes as agents activate

## Context

In the Herdr desktop app, `good-vibes implement` pre-allocates a static grid of 2 to 6 placeholder terminal panes
(`slot 0`, `slot 1`, ...) to the right of the run terminal at run start and keeps them open for the entire run.

```mermaid
flowchart LR
  RUN["Run terminal<br/>(squeezed left half)"]
  subgraph Grid["Static placeholder grid (always open)"]
    S0["slot 0<br/>(blank during verify/review)"]
    S1["slot 1<br/>(blank during worker/verify)"]
  end
  RUN --- Grid
```

- **Blank windows dominate the tab.** During a worker turn, reviewer slots sit empty displaying placeholder text. During
  verify gates, handoffs, and pauses between turns, every slot sits blank. Even during a single-reviewer phase, at least
  half the right-hand region is an idle placeholder most of the time.
- **Users close the panes by hand.** Because blank `"slot x"` panes waste half the terminal width and add visual
  clutter, people routinely close them manually—defeating the point of showing live agents beside the dashboard.
- **The dashboard loses width when nothing is running.** Pre-splitting the tab at startup forces the run terminal into a
  narrow column even when no agent is active.

## Goals and non-goals

**Why now:** The run tab already hosts the status-only dashboard on the left and native Herdr agents on the right.
Making agent panes appear only when an agent is actually active removes the blank-slot clutter and gives the dashboard
full width whenever no agent is running.

**Goals:**

- **Open panes on activation.** Create or attach a native pane to the right of the run terminal only when an agent
  begins an active turn (worker, reviewer, or final-gate agent), rather than pre-creating placeholder slots at run
  start.
- **Close panes on deactivation.** Remove an agent's pane when its turn finishes or the agent stops, returning that
  width to the remaining active panes or back to the run terminal when no agents are active.
- **Scale cleanly with concurrency.** Show one pane to the right when one agent is active (such as a solo worker or
  single reviewer), and tile multiple panes on the right only while multiple agents run concurrently (such as parallel
  reviewers or parallel phase lanes), up to a sensible cap.
- **Keep blocked agents visible.** When an agent blocks and needs a person's input, keep its pane open (opening it if it
  was not already shown) so the person can answer directly, then close the pane once the agent unblocks and completes
  its turn.
- **Respect focus and fail safely.** Keep warm spares hidden as sub-agents until adopted for an active turn, restore the
  person's focus on best effort when panes open or close, and keep the run working as hidden sub-agents if any Herdr
  pane command fails.

**Non-goals:**

- Changing the legacy Herdr terminal multiplexer's pane behavior.
- Changing how `good-vibes` drives turns, detects completion, warms spares, or collects usage from Herdr-hosted agents.
- Redesigning the Herdr sidebar panel or the terminal dashboard itself (covered separately).
- Keeping cleanly finished agent panes open after a run ends; transcripts remain in the run folder and blocked/failed
  agents can still be inspected.

## Decision

### Before

```mermaid
flowchart LR
  START[Run starts] -->|pre-open 2..6 panes| SLOTS["Static placeholder slots<br/>('slot 0', 'slot 1' always visible)"]
  ACTIVE[Agent turn starts] -->|swap into slot| SLOTS
  IDLE[Agent turn ends] -->|revert to placeholder| SLOTS
```

### After

```mermaid
flowchart LR
  START[Run starts] -->|no panes opened| FULL["Run terminal<br/>(full tab width)"]:::new
  ACTIVE[Agent turn starts] -->|open pane on right| LIVE["Active agent pane(s)<br/>beside run terminal"]:::new
  BLOCKED[Agent blocks] -->|keep pane open| LIVE
  IDLE[Agent turn ends] -->|close pane| FULL
  SPARE[Warm spare] -.->|stays hidden sub-agent| FULL

  classDef new fill:#d4f4dd,stroke:#2a7
```

Replace the pre-allocated placeholder-slot grid with a dynamic active-pane manager in the run's Herdr tab: start with no
placeholder panes, open a pane to the right of the run terminal when an agent starts an active turn, tile additional
panes only while multiple agents run simultaneously, keep a blocked agent's pane open until cleared, and close each pane
when its turn completes.

This beats keeping static placeholder slots (even with quieter placeholder text) because empty panes still steal half
the tab's width during verify gates, handoffs, and single-agent turns. It also beats opening panes in a separate space
because the person loses side-by-side visibility of the active agent and the dashboard in one tab. Removing placeholder
terminals also eliminates the slot-repair and placeholder-labeling machinery required to keep empty panes alive.

- **Complexity: medium** — replacing the fixed placeholder grid with dynamic open-on-active and close-on-inactive panes
  requires coordinating pane topology, focus restoration, blocked-agent retention, warm-spare transitions, and resume
  behavior across concurrent lanes.
- **Risk: high** — dynamic pane creation and closure interact directly with the live Herdr desktop app window and focus
  state, and automated tests rely on fake app and core clients rather than the real desktop app, though pane failures
  remain isolated from the underlying run.

## Overview

```mermaid
flowchart LR
  subgraph Before
    B1[Run starts] -->|pre-open 2..6 placeholder panes| B2["Static 'slot N' grid<br/>always open"]
    B3[Turn starts] -->|swap agent into slot| B2
    B4[Turn ends] -->|revert to placeholder| B2
  end
  subgraph After
    A1[Run starts] -->|OpenWall: locate run pane only| A2["Run terminal<br/>full tab width"]:::new
    A3[Turn starts] -->|Grid.Show: split RunPane right,<br/>extra agents down, cap 6| A4["Ephemeral agent pane(s)"]:::new
    A5[Turn settles cleanly] -->|Grid.Hide: detach + kill placeholder| A2
    A6[Turn blocks] -->|pane stays open| A4
    A4 -->|Answered settles| A5
    A7[Run finishes cleanly] -->|Grid.Close| A2
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

## Consequences

- Easier: The dashboard keeps the full tab width whenever no agent runs. Verify gates, handoffs, and pauses show no
  blank panes, and nobody closes panes by hand.
- Easier: Pane code is smaller. The matrix shape, dead-slot repair, and recorded-tab reuse are gone. Concurrent agents
  just stack down from the last open pane.
- Easier: Agent panes always open in the run's tab, even if the person has switched to another tab. This works because
  `Show` splits the explicit `RunPane` ID.
- Harder: Pane open and close now happen on every turn, not once per swap. Each one touches the live Herdr window and
  its focus. A brief focus flicker happens on each open, with best-effort restore.
- Harder: Correctness leans on `terminal.show {pane}` with no terminal detaching the agent, and on killing the
  placeholder closing the pane without killing the agent. Tests use fakes; the real app is unverified (see Follow-ups).
- Revisit: The 6-agent cap. Agents past it run hidden and get no pane. Nothing tells the person this beyond the guide.
- Revisit: Cleanly finished panes close right away. A person who wants to read a finished reviewer's output must use the
  run folder transcripts.

## Alternatives considered

- Keep static placeholder slots with quieter text: rejected. Empty panes still take half the tab during verify,
  handoffs, and single-agent turns.
- Open agents in a separate space: rejected. The person loses the side-by-side view of the dashboard and the active
  agent.
- `terminal.keep {place: "right"}` and `terminal.park`: rejected. `keep` acts on the focused pane or tab, so a person
  who switches tabs mid-run would get agents in the wrong tab. `pane.split` on the explicit `RunPane` ID avoids this.
- A 2-column matrix for concurrent panes: rejected. Concurrent agents are rare, so plain stacking (`right` first, `down`
  after, cap 6) removes all shape and neighbor-repair code.

## Implementation notes

- The design's resume-and-clean behavior grew beyond `finish` and `Answered`. A resumed turn that settles cleanly also
  hides its pane, so a cleared dialog hold leaves no stale pane.
- `Grid.Close` runs from `Start`'s success path, not from `finish`. This covers both the normal and the resync
  completion paths. A stop or blocker leaves panes open on purpose.
- `NewGrid` does not receive a terminal from `ensureWall`. For the stale-`RunPane` retry, the grid reads the run
  terminal from `WallOptions.Terminal` or `HC_TERMINAL_ID` in its environment.
- A failed split or show no longer disables the grid. It cleans up its placeholder, warns, and the next activation
  retries. Only a missing `herdr-app` disables it.
- Stale cleanup at `OpenWall` lists with `hc ls --all`. It removes finished placeholders but kills only live ones,
  matching `gv.run` plus `gv.role=slot` so agents and user terminals are never touched. `hc rm` right after `hc kill`
  stays best-effort.
- `docs/decisions/herdr/herdr-agent-grid.md` still describes the old static grid. It is history; this ADR supersedes it.

## Follow-ups

- Run the manual desktop Herdr pass the design called for. Watch one change through work, verify, review, fix, and
  approve. Confirm panes open on active turns, close on clean ones, stay open for a blocked agent, and that the detached
  worker survives its placeholder being killed.
- Decide what to do at the 6-agent cap. Options: show a warning in the dashboard, or queue panes as others close.
- Consider a way to keep a finished agent's pane open on request (for example a config flag), for people who want to
  read output after the turn.
