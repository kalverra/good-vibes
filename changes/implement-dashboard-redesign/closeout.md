# Close-out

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

- Merge open findings across parallel rejecting lanes into one `OpenFindings` list, ordering by phase and reviewer, so
  a second lane's issues are not hidden.
- Include final-gate findings held only in the run's gate result in `OpenFindings`, so gate-owned doc findings reach the
  Review Issues section without waiting for a verdict file.
- Add scroll keys and a scroll offset to the Event Log pane, building on `renderLogBody` and the `logPane` branch of
  `renderStatusPane`.
- Clear Review Issues from a live approval event rather than waiting for the next run-view reload.
- Expose parsed `OpenFindings` in the `internal/feed` JSON once the Herdr panel or another feed consumer can use them.
- Reclaim the reserved compact drawer rows when hosted mode draws no drawer, returning the height to the stats band.
- Give Focus Mode a log view, or a direct key that opens the log without first returning to Overview.
