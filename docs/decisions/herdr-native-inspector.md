---
id: adr-herdr-native-inspector
title: Use native Herdr agent panes for live inspection
type: decision
summary: 'A run with one worker and one reviewer would look like this: Move the existing role-slot agent grid into the run''s Herdr tab, beside the run terminal, and give the dashboard a Herdr-specific status-only composition.'
area: herdr
closed: "2026-11-15"
---

# Use native Herdr agent panes for live inspection

## Context

The dashboard's Live Inspector is empty for the whole run when `implement.runner = "herdr"`. The headless harness path
emits the tool calls and assistant text that fill that pane. The Herdr runner instead sends prompts to interactive agent
terminals, so those events never reach the dashboard. This affects every hosted harness, not just OpenCode.

Herdr already shows the better view. In the run that exposed this, the dashboard's inspector contained only the worker's
identity line while the worker's native terminal showed its live thoughts, edits, commands, and status. That terminal
sat in a separate agent-grid space, away from the dashboard.

```mermaid
flowchart LR
  subgraph Run tab
    D[Dashboard<br/>plan + empty Live Inspector]
  end
  subgraph Separate agent space
    W[Native worker terminal<br/>live and useful]
    R[Native reviewer terminals]
  end
  D -.person switches spaces.-> W
```

The current split wastes nearly half the dashboard and still makes the person go elsewhere to see the agent.
Reconstructing the terminal from screen reads would add another lossy harness renderer to fix the symptom.

## Goals and non-goals

**Why now:** the desktop app is the one place where the dashboard cannot provide its main detail view. The native agent
UI already solves that problem without another stream decoder.

**Success looks like:**

- A Herdr run keeps its dashboard and live agents in one tab: run status on the left, native agent panes on the right.
- The dashboard stops reserving space for a Live Inspector that the Herdr runner cannot fill. Its plan, roster, gates,
  checks, event log, and usage remain available.
- Worker and reviewer panes show real harness output as it happens and remain directly interactive when an agent blocks.
- Roles keep stable slots across fresh sessions, warm spares, resume, and parallel lanes. Showing or replacing an agent
  does not newly disrupt the person's focus.
- A display failure leaves the run working and gives the dashboard a useful single-column layout rather than a blank
  inspector.

**Non-goals:**

- Scraping terminal screens or teaching Herdr-hosted adapters to reproduce the headless JSON stream.
- Changing harness prompts, turn ownership, review, verification, or run results.
- Replacing the dashboard used by headless runs; its Live Inspector still has a real stream to show.
- Changing the legacy multiplexer's pane behavior or removing the standalone `watch` command.
- Rebuilding Herdr's own terminal UI inside a good-vibes mod.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BD[Run tab<br/>dashboard + empty inspector]
    BW[Separate space<br/>native agent grid]
    BD -.switch space.-> BW
  end

  subgraph After
    direction LR
    AD[Run dashboard<br/>status only, no empty inspector]:::new
    AG[Native agent grid<br/>worker + reviewers]:::new
    AD --- AG
  end

  classDef new fill:#d4f4dd,stroke:#2a7
```

A run with one worker and one reviewer would look like this:

```text
┌ good-vibes / gv fixing-checks ──────────────────────────────────────────────────────┐
│ good-vibes implement · fixing-checks · med              Tasks 0/3 · 1m22s            │
├───────────────────────────────────────────┬──────────────────────────────────────────┤
│ Phase 1: Run and reuse fixing checks      │ fixing-checks-worker-phase1              │
│ ● 1. Add fix = true ...         working   │ ⠋ Now the gate run loop:                 │
│ ○ 2. Attribute each live check ...        │ + 2 edits · 6 reads                      │
│ ○ 3. Record successful checks ...         │                                          │
│                                           │                                          │
│ [worker: working] [reviewer: waiting]     ├──────────────────────────────────────────┤
│ [verify: waiting] [gate: 0 issues]        │ fixing-checks-reviewer-phase1            │
│                                           │ ○ waiting for review                     │
│ Event Log                                 │                                          │
│ 04:16 task 1, round 1 started             │                                          │
│ 04:16 worker · opencode · mid             │                                          │
│                                           │                                          │
│ u usage · agents use Herdr focus/zoom     │                                          │
└───────────────────────────────────────────┴──────────────────────────────────────────┘
```

Move the existing role-slot agent grid into the run's Herdr tab, beside the run terminal, and give the dashboard a
Herdr-specific status-only composition. Native terminals take over live inspection; good-vibes keeps orchestration
status and history. The existing placeholder and slot model still keeps panes stable while agents are replaced, and all
lanes share the same grid.

This beats populating the inspector by polling `hc read`: terminal snapshots are incomplete while an agent works, lose
the harness's interactive behavior, and duplicate a UI Herdr already renders. It beats merely hiding the inspector
because the person still has to leave the run tab to find the agents. It also removes the separate agent space instead
of adding another view to manage.

Effort is medium: the change reuses the hosting and slot lifecycle, but it coordinates terminal focus, dashboard layout,
placement failures, resume, and parallel lanes across the CLI, runner, and TUI. The architecture's Herdr integration
section needs to show that Herdr owns native agent inspection while the dashboard owns run status.

## Consequences

Desktop Herdr runs now show live worker and reviewer terminals beside a status-only dashboard in the run's own tab,
without switching spaces or rebuilding terminal UI inside good-vibes. Removing the empty Live Inspector reclaims full
width for the plan, lanes, roster, gates, inline verification details, and Event Log or Usage.

Sharing the run's tab couples tab closure to the run terminal and makes ownership boundaries stricter. The feed bumped
to version 8 with `wall.run_tab` so the embedded Herdr panel never claims, renames, or closes the user's project space,
while keeping legacy separate-space walls working.

Two things are worth revisiting if they become noticeable: `Grid.Show` still relies on best-effort focus snapshot and
restoration around `terminal.show`, and hosted runs still write agent log entries into bounded inspector buffers that
the UI never renders.

## Alternatives considered

- **Polling `hc read` into the Live Inspector:** Rejected because snapshots are incomplete mid-turn, lose interactive
  harness behavior, and duplicate a UI Herdr already renders natively.
- **Hiding the empty inspector without moving the grid:** Rejected because the person would still have to leave the run
  tab to watch or unblock agents.
- **Using `spaceAt(worktree)` in the panel for shared tabs:** Rejected because native agent panes report the worktree as
  their cwd from inside the project space, risking claiming and closing the project space on worktree cleanup.
- **Falling back to the headless inspector on wall failure:** Rejected because failed-grid agents remain reachable as
  Herdr sub-agents, whereas the headless inspector would stay permanently empty.
- **Adding a separate hosted renderer or migrating live grids on resume:** Rejected in favor of reusing
  `renderMasterPane` and `renderCompact` with an inline verification block, and reusing saved grids in place without
  duplicating panes.

## Implementation notes

- **Snapshot before topology mutation:** The design placed the focus snapshot right before `terminal.show`, but
  implementation takes it before slot claim, growth, and repair too so a failed `herdr-app status` leaves the wall
  untouched. Partial status replies restore only the fields reported.
- **Repair split direction:** Dead slots in later rows repair by splitting the row above's first slot down
  (`splitNeighbor`) rather than the nearest previous slot, keeping rebuilt rows aligned with `runTabShape`.
- **Placeholder branch and resume:** `pane.split` opens placeholders in the run tab's project folder until an agent
  starts in the worktree (`--cwd`). Resuming from another terminal keeps the saved grid in its original recorded tab;
  the panel's Worktree button navigates back to it.
- **Unchanged limits:** The six-slot cap and overflow behavior stay as-is, and hosted runs still record capped inspector
  log entries in memory without rendering them.
- **Verification scope:** All automated checks used fake `herdr-app`/`hc` clients, stubbed `node` modules for
  `spaces.js`, and model-rendered TUI frames; the real desktop Herdr interactive and screenshot pass was not run.

## Follow-ups

- Run the manual desktop Herdr verification pass: single-role and parallel-lane runs, focus restoration across tabs,
  blocked reviewer interaction, failed verify tail, closed-slot recovery, worktree cleanup, and ordinary/compact
  screenshots.
- Request a non-focusing `terminal.show` option in Herdr if real-app placement causes visible focus flicker.
- Skip writing to `dashModel` inspector log buffers when `HostedAgents` is true.
