---
slug: herdr-dynamic-agent-panes
status: implementing
created: "2026-12-07"
summary: Open native Herdr agent panes to the right of the run terminal only while agents are actively running, and close them when agents deactivate instead of keeping blank placeholder slots open.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-07T15:49:04Z"
area: herdr
replaces:
    - herdr-agent-grid
complexity: medium
risk: high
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
