---
id: adr-implement-dashboard-redesign
title: Redesign implement live dashboard around stage, active components, review issues, and cost
type: decision
summary: Rebuild the live implement dashboard around stage progress, active component timers, visible review issues, and multi-level cost and time stats, adapting smoothly to terminal width while moving the Event Log behind a toggle.
area: tui
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/runview
    - internal/tui
related:
    - commands
    - config
    - configuration
    - glossary
    - herdr
closed: "2026-12-07"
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

## Overview

The live dashboard moved from an Event-Log-centered, 96-column-capped strip to a responsive status view led by the
current stage, with parsed review findings and cost stats on the main canvas.

```mermaid
flowchart TD
  subgraph Before
    B1["Header"]
    B2["Verbose plan"]
    B3["AGENTS strip + duplicate gate row"]
    B4["Event Log default, ~60% of height"]
    B5["Usage hidden behind u"]
    B1 --> B2 --> B3 --> B4
    B4 -. "u" .-> B5
  end

  subgraph After
    A1["Header + Stage bar: phase/task, Work → Verify → Review → Fix, round, timer"]
    A2["Compact plan: numbered phases, folded done/queued work"]
    A3["COMPONENTS: worker, reviewers, verify, with live durations"]
    A4["REVIEW ISSUES: parsed findings, hidden once approved"]
    A5["Cost & Stats: totals, token split, by role/stage/model"]
    A6["Event Log full body behind l (esc or l returns)"]
    A7["Alert strip for warnings, holds, conflicts"]
    A1 --> A2 --> A3 --> A4 --> A5
    A1 -. "press l" .-> A6
    A7 -. "stays visible in both views" .-> A1
  end
```

On hosted terminals the layout is one column at 80–119 columns and splits into a status column plus a Cost & Stats
column at 120 or wider, up to a 180-column ceiling. Headless Overview keeps the Live Inspector beside the new status
column.

## Consequences

- Easier: reading the run's position now takes one glance at the Stage bar instead of cross-referencing the worker,
  reviewer, and gate rows.
- Easier: the reviewer's actual findings are visible in the dashboard, so diagnosing a changes request no longer
  requires opening verdict files.
- Easier: cost, token split, cache rate, and time breakdowns are always on screen instead of behind a keypress, and wide
  terminals use their width.
- Easier: warnings, holds, and conflict forecasts stay visible while the Event Log is open.
- Harder: more sections compete for vertical space on short terminals, so the plan, review issues, and stats can each
  lose rows or disappear whole.
- Harder: routine log reading now costs a keypress, and the log remains a tail with no scrollback.
- Revisit: review findings from parallel rejecting lanes are not merged, and final-gate findings that exist only in the
  run's stored gate result do not appear.
- Revisit: a loaded Review Issues list can outlive a live approval until the next view reload.

## Alternatives considered

- **Keep a short Event Log tail on the main screen.** Rejected because even three timestamped `gv · ...` lines compete
  with Review Issues and stats, and add nothing the Stage bar and components do not already show.
- **Add tabs (`1 Status`, `2 Cost`, `3 Issues`, `4 Log`).** Rejected because every tab hides one of the four signals the
  change exists to show together; the wide two-column split answers the same question without keypresses.
- **Tweak the existing AGENTS strip and keep the 96-column cap.** Rejected because the defect is budget allocation:
  capping width and reserving most height for the log forces stage, timers, findings, and costs to truncate or hide.
- **Keep the `u` Usage pane alongside the new stats band.** Rejected once Cost & Stats became always visible; two
  renderers of the same breakdown would drift. The old pane and its renderer were removed.
- **Draw the Event Log beside the stats band instead of swapping the body.** Rejected because the design calls for the
  log to take the body, and a full-width log is more useful while debugging than a log squeezed next to stats.
- **Keep the expanded Final gate plan row until the components phase.** Deferred rather than chosen: compacting it
  during the plan work would have removed the only visible gate checks until the COMPONENTS table landed.

## Implementation notes

- The Event Log shipped as a tail, not a scrollable pane. The design said "scrollable/tailed" but named no scroll keys,
  and no scroll model existed; a user who needs older lines must widen the pane or rely on the run artifacts.
- Cost & Stats appears only once the run view records usage. Before that the header carries the totals and a wide hosted
  pane stays single-column; a run that records no usage never gets the split.
- On short terminals the stats band sheds whole tables in priority order—By Model first, then By Stage—so only totals
  and the token split may remain. Sections are dropped whole rather than clipped.
- Review Issues draws from the last loaded run view, falling back to the live verdict stream before a reload. After a
  clean approval, a list loaded before the approval can remain until the next view reload; the live fallback itself
  clears as soon as `changesRequested` clears.
- In a parallel group where two lanes request changes, only the first active lane's findings are exposed, matching the
  design's singular "the active phase's" wording.
- Final-gate findings are read from verdict files. A gate-owned high-level doc finding stored only in the run's gate
  result stays invisible until a reviewer writes it into a verdict.
- Focus Mode has no log pane; returning to Overview with `esc` is required before `l` works.
- Hosted compact frames still reserve drawer rows in `compactLayout` even though no drawer is drawn. The rows go unused
  but do not clip the frame.
- `runview`'s `OpenFindings` stays out of the `internal/feed` wire format. No feed consumer has needed it yet.

## Follow-ups

- Merge open findings across parallel rejecting lanes into one `OpenFindings` list, ordering by phase and reviewer, so a
  second lane's issues are not hidden.
- Include final-gate findings held only in the run's gate result in `OpenFindings`, so gate-owned doc findings reach the
  Review Issues section without waiting for a verdict file.
- Add scroll keys and a scroll offset to the Event Log pane, building on `renderLogBody` and the `logPane` branch of
  `renderStatusPane`.
- Clear Review Issues from a live approval event rather than waiting for the next run-view reload.
- Expose parsed `OpenFindings` in the `internal/feed` JSON once the Herdr panel or another feed consumer can use them.
- Reclaim the reserved compact drawer rows when hosted mode draws no drawer, returning the height to the stats band.
- Give Focus Mode a log view, or a direct key that opens the log without first returning to Overview.

## Docs checked

- docs/concepts/configuration.md — still true: the only change under `internal/config` is a comment edit in
  `defaults.toml` (the `implement.ui` dashboard wording). The doc covers config layers, order, env naming, and profiles;
  none of that changed. (docs:claude@claude-sonnet-5-5)
