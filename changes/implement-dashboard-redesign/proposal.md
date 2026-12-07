---
slug: implement-dashboard-redesign
status: implementing
created: "2026-12-07"
summary: Rebuild the live implement dashboard around stage progress, active component timers, visible review issues, and multi-level cost and time stats, adapting smoothly to terminal width while moving the Event Log behind a toggle.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-07T15:49:04Z"
area: tui
amends:
    - glossary
complexity: medium
risk: medium
---

# Redesign implement live dashboard around stage, active components, review issues, and cost

## Context

The live `implement` dashboard buries the signals a person actually checks while a run is in flight and spends most of
the screen on low-value noise.

```mermaid
flowchart TD
  HDR["Header: slug · ratings · tasks · total $ · time"]
  PLAN["Plan: long wrapped/truncated phase & task prose"]
  AGENTS["AGENTS strip (capped at 96 cols):<br/>worker · reviewer ('5 issues') · verify (truncated) · gate (duplicates reviewer/worker)"]
  LOG["Event Log (~60% of screen height):<br/>repetitive timestamped gv lines"]
  USAGE["Usage & cost breakdown<br/>(hidden behind 'u' toggle)"]
  HDR --> PLAN --> AGENTS --> LOG
  LOG -. "press u" .-> USAGE
```

- **No clear stage indicator.** Knowing where a run sits in the loop requires piecing together the worker row
  (`Round 2: Fixing`), the gate row (`loopback round 2`), and the expanded phase list.
- **Hidden cost and time stats.** Run totals sit in the header, but per-stage, per-role, per-model, and time-ledger
  breakdowns are hidden behind `u` while the Event Log consumes roughly 60% of the screen with repetitive `gv · ...`
  lines that are rarely read outside debugging.
- **Opaque review findings.** When a reviewer requests changes, the dashboard shows only a count (`5 issues`) and
  truncates the verdict detail. The person cannot see what the reviewer actually flagged without leaving the dashboard
  to open a verdict file.
- **Cramped, non-responsive width.** In hosted mode the dashboard is hard-capped at 96 columns, so widening the terminal
  leaves dead space while mid-row details (`phase 2 revie...`, `test ✓ 1m2...`, `[x][✓][x] 5 is...`) still truncate.
- **Redundant rows and verbose plan text.** The `gate` row repeats the reviewer's issue count and the worker's round
  state, while completed tasks and long phase descriptions crowd the top of the screen with prose that gets cut off
  anyway.

## Goals and non-goals

**Why now:** The prior TUI redesign established a calm visual palette and launchpad start flow, but left the live
dashboard's information hierarchy centered on the Event Log and a fixed 96-column strip. Fixing the live view makes
hands-off runs legible at a glance.

**Goals:**

- **Make the current stage unmistakable.** Show a dedicated stage and pipeline indicator (phase, task, and loop step
  such as Work, Verify, Review, Fix, Final Gate, or Close, with round progress) at the top of the body.
- **Show active components and live durations clearly.** List running and current-stage components (worker, reviewers,
  verify checks, final gate) with live elapsed timers and total check duration, without repeating the same state across
  duplicate rows.
- **Surface review issues directly.** Show the actual parsed findings from the latest review (category, location when
  present, and a concise summary) whenever a review requests changes or leaves open findings, collapsing automatically
  once approved.
- **Promote costs and stats to the primary view.** Display run spend, token split, cache hit rate, and time breakdown
  across levels (run total, per phase/stage, per agent/role, and per model) by default instead of hiding them behind a
  toggle.
- **Adapt to terminal width.** Drop the artificial 96-column cap on the hosted dashboard so widening the terminal
  expands columns or opens a balanced two-column status layout, and narrowing degrades gracefully without truncating
  core signals.
- **Deprioritize the Event Log and shorten plan prose.** Move the full Event Log behind a toggle key (`l` for log),
  keeping only critical warnings or holds visible on the main screen, and render phases and tasks as compact numbered
  summaries rather than full prose.

**Non-goals:**

- Changing orchestration logic, review verdicts, verify gates, or run state persistence formats.
- Replacing the Herdr desktop panel or changing the JSON status feed's existing consumers beyond exposing parsed review
  issue summaries in the shared run view.
- Removing the Live Inspector from headless (non-hosted) runs; headless runs keep the inspector while adopting the
  cleaner status hierarchy on the left.
- Changing Herdr desktop-app pane creation or closure (covered separately).

## Decision

### Before

```mermaid
flowchart TD
  subgraph Hosted["Hosted dashboard (hard-capped at 96 cols)"]
    B1[Header]
    B2[Verbose Plan]
    B3[AGENTS + duplicate gate row]
    B4["Event Log (default, ~60% height)"]
    B5["Usage (hidden behind u)"]
    B1 --> B2 --> B3 --> B4
    B4 -. "u" .-> B5
  end
```

### After

```mermaid
flowchart TD
  subgraph Wide["Responsive dashboard (adapts to terminal width)"]
    A1["Header: slug · ratings · progress · total $ · elapsed"]
    A2["Stage bar: Phase / Task · Work → Verify → Review → Fix · Round"]:::new
    subgraph Left["Primary status column"]
      A3["Compact Plan: numbered phases & short task summaries"]:::new
      A4["Active Components: worker, reviewers, verify checks + live timers"]:::new
      A5["Review Issues: parsed findings when changes requested"]:::new
    end
    subgraph Right["Stats column (stacks below on medium/narrow)"]
      A6["Cost & Stats: run total, per-phase, per-role, per-model, time ledger"]:::new
    end
    A7["Event Log (on demand via 'l' toggle)"]:::new
    A1 --> A2
    A2 --> Left
    A2 --> Right
    Left -. "press l" .-> A7
  end

  classDef new fill:#d4f4dd,stroke:#2a7
```

Rebuild the live `implement` dashboard around four primary bands—a stage pipeline bar, a compact numbered plan, active
components with live durations, and parsed review issues—paired with always-visible multi-level cost and time stats,
while moving the Event Log behind an on-demand toggle (`l`) and letting the layout scale across narrow, medium, and wide
terminals.

This beats incremental tweaks to the existing `AGENTS` strip and Event Log because the current layout's core defect is
its budget allocation: reserving most of the screen for a raw log and capping hosted width at 96 columns forces every
useful signal (stage, timers, check results, review findings, and costs) to either truncate or hide behind a keypress.
Promoting stats and review findings onto the main canvas—and letting wide terminals place stats beside status—gives
immediate situational awareness without adding new screens or chrome.

- **Complexity: medium** — reshaping the live dashboard across narrow, medium, and wide breakpoints, surfacing parsed
  review findings through the shared run view, and promoting multi-level cost and time breakdowns requires coordinating
  state, height budgets, and rendering across both hosted and headless dashboard modes.
- **Risk: medium** — layout regressions, clipping, or broken key toggles disrupt interactive run monitoring and visual
  quality is only partially covered by string and model-frame tests, though no persistent run state or git history is at
  risk.
- **Amends glossary** — updates the **Hosted dashboard** definition in `GLOSSARY.md` because the hosted view now centers
  on stage, active components, review issues, and stats with an on-demand Event Log rather than defaulting to Event Log
  or Usage.
