---
slug: tui-master-detail
status: implementing
created: "2026-11-13"
effort: medium
---

# Master-detail implement TUI layout

## Context

The live `implement` dashboard opens in Overview Mode as a three-tier vertical stack: the execution plan on top, a row
of agent cards in the middle, and a split bottom drawer for Global Activity and the Live Inspector. On a wide terminal
this layout wastes space and buries the signals an operator actually watches:

1. **Empty top-right space and a cramped inspector.** The plan caps its width at 100 columns, leaving the right half of
   wide terminals blank while squeezing the bottom Live Inspector to at most 10 rows.
2. **Completed work drowns out active work.** Finished tasks keep their full multi-line descriptions, pushing active
   steps down, while an active Final Gate renders as a single muted line and cost/time columns shift with title width.
   Completed phases render in full bright green and active phases in bright magenta, so nothing stands out visually.
3. **Verification gates lack first-class visibility.** Agent cards show worker, reviewers, and Gate Consensus, with
   mismatched cost precision against the header, while worker cards leave half their body blank and verification checks
   hide inside a single pipeline line.
4. **Raw stream fragments flood Global Activity.** Every text fragment and punctuation token from harness streams
   (`...`, `*`, `-`) enters the global log alongside lifecycle events, while the Live Inspector splits tools and
   thoughts into separate un-interleaved lists.

```mermaid
flowchart TB
  Header["HUD Header (full width)"] --> Plan["Execution Plan (<=100 cols | dead space on right)"]
  Plan --> Cards["Agent Cards + Gate Consensus"]
  Cards --> Drawer["Cramped Bottom Drawer (<=10 rows): Global Activity | Live Inspector"]
```

## Goals and non-goals

**Why now:** With `herdr-agent-grid` moving the single live run view into the run terminal, the dashboard is the primary
screen for watching orchestrated runs. Fixing its layout, hierarchy, and signal-to-noise ratio makes runs scannable at a
glance without constantly switching to Focus Mode.

**Success looks like:**

- Overview Mode uses a two-column master-detail split: the Execution Plan, Roster & Gates, and Event Log (or Usage)
  stack on the left (~55%), while the Live Inspector fills the full body height on the right (~45%).
- Completed and queued tasks collapse to one truncated line with fixed-width right-aligned cost and duration columns;
  only the active task or active Final Gate expands to show wrapped details and live verification check badges.
- A dedicated Verify Gate card joins the worker, reviewer, and Gate Consensus cards in a responsive roster grid, worker
  cards show their active step, and cost precision is consistent across the HUD, plan, and cards.
- The Event Log shows only run lifecycle transitions, verification/review outcomes, and errors; raw agent tool calls,
  chronological thoughts, and running/failed verification check output live in the Live Inspector.
- Completed phases and tasks drop to muted gray with a green check glyph, reserving bright colors for active work,
  warnings, and errors, and footer keys read as distinct badges.
- Focus Mode (`v`), `1`–`9` agent pinning, `u` usage toggle, `f` auto-follow, and narrow `<80×20` compact degradation
  continue to work cleanly.

**Non-goals:**

- Adding historical per-task verification check arrays to persisted run checkpoints (only live/current task, lane, and
  final-gate checks render badges; completed tasks show `✓`).
- Changing orchestrator execution, verify/review rules, `good-vibes watch`, the start role picker, or the landing
  screen.
- Replacing external `a` session attach with an embedded PTY.

## Decision

```mermaid
flowchart LR
  subgraph Before["Before: 3-tier vertical stack"]
    BP["Plan (<=100 cols)"] --> BC["Agent Cards"] --> BD["Activity (noisy) | Inspector (cramped)"]
  end

  subgraph After["After: 2-column Master-Detail"]
    direction LR
    subgraph Left["Left Master (~55%)"]
      LP["Execution Plan (collapsed done, active expanded, aligned cols)"]
      LC["Roster Grid (Worker, Reviewers, Verify Gate, Consensus)"]
      LE["Event Log (lifecycle only) / Usage (u)"]
      LP --> LC --> LE
    end
    subgraph Right["Right Detail (~45%, full height)"]
      RI["Live Inspector (chronological stream + Verify Gate output)"]:::new
    end
  end

  classDef new stroke-width:2px
```

Replace the three-tier Overview Mode with a two-column master-detail split under the full-width HUD header and above the
footer. Put the Execution Plan, responsive Roster & Gates card grid, and lifecycle Event Log in the left column, and
give the Live Inspector the full body height on the right. Apply progressive disclosure and tabular alignment to the
plan, elevate active Final Gate and Verification Gate states to first-class UI elements, route raw harness stream notes
exclusively to a chronological Live Inspector (with fragment cleanup), and tone down completed items to muted gray while
styling footer keys as badges.

**Why this way:** Keeping Overview Mode as a vertical stack with wider plan wrapping would still leave the Live
Inspector vertically starved and require `v` Focus Mode just to read tool calls or check failures. Switching Overview
Mode to full-screen tabs would hide the plan and roster while reading the stream. A master-detail split keeps the run
map, roster, lifecycle history, and full-height inspector visible simultaneously, while letting `v` remain a deep-focus
zoom mode for small panes or full verdict breakdowns.

**Effort is `medium`:** the change spans dashboard layout geometry, responsive card-grid sizing, plan/gate progressive
disclosure, event filtering vs. chronological stream buffering, and styling across wide, medium, and compact viewports,
while keeping `runview` and non-dashboard TUI screens intact.
