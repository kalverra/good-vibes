# Close-out

## Overview

One calm visual system now feeds every terminal surface, and the start screen is a launchpad-first flow instead of a
permanent two-pane split.

```mermaid
flowchart TD
  STYLES[styles.go<br/>default fg · two grays · one accent<br/>muted ok/warn/fail · contentWidth<br/>renderHeaderBar · renderFooterHints · risk/status badges]
  STYLES --> LP[Launchpad<br/>preset · worker · reviewers · cadence · next task]
  LP -->|p| CUST[Phase Customizer<br/>per-phase overrides · final gate row]
  LP -->|w / r| PICK[Model Picker<br/>model · provider · cost · IQ · speed]
  CUST -->|w / r| PICK
  STYLES --> BOUND[Boundary picker<br/>same row grammar and footer]
  STYLES --> DASH[Dashboard<br/>AGENTS strip · muted tool labels · plain footer]
  STYLES --> LAND[Landing screen<br/>shared header · metadata rows · action rows]
  STYLES --> REP[Run report<br/>aligned stats and model table]
```

## Consequences

- **Easier:** A new TUI view starts from the same palette, header bar, footer hints, width cap, and risk/status badges,
  so surfaces read as one tool.
- **Easier:** The common run is one screen. A person confirms a pair and starts, and per-phase edits sit one `p`
  keypress away.
- **Easier:** The dashboard fits four or five agents in the vertical space the old cards used for one, leaving more room
  for the plan and live output.
- **Easier:** Start-screen tests drive the real Launchpad and Phase Customizer key paths, so they assert `Selection` and
  roster behavior instead of a view nobody could reach.
- **Harder:** More view states now need their keymaps and transitions held together, and reopening the Launchpad after
  a customizer round trip depends on the single `initScope` reset path.
- **Harder:** The customizer compares each cell with a run baseline that it rebuilds on every render, so rendering and
  reset logic are coupled to orchestration defaults.
- **Harder:** The end-of-run report has no terminal width, so its reading width is fixed rather than measured.
- **Revisit:** Whether to expose a round-budget control. The design promised `m rounds`, but `orchestrate.Draft` still
  has no rounds setter.
- **Revisit:** The `AGENTS` strip on very short terminals, where agent rows can be trimmed down to the header alone.

## Alternatives considered

- **Keep the two-pane start screen and only calm the colors (rejected).** It still repeats defaults on every phase row,
  wastes space on wide terminals, and truncates phase text on half-screen widths. The split forces per-phase detail
  onto the 90% case that only needs one worker and one reviewer cadence.
- **Keep boxed agent cards and restyle them (rejected).** Each card costs six or more vertical lines, squeezing the plan
  and activity log. A one-line strip fits several agents in the same space and aligns statuses vertically.
- **Keep a permanent right-hand phase detail pane (rejected).** It was replaced by a two-line context footer under the
  customizer table, which gives the same task count, ratings, risk reason, and next task without reserving a column.
- **Keep the old roster helpers as a test-only path (rejected).** They had no production caller, so the final gate
  deleted the whole dead start-screen layer and rewrote its tests through the live key paths. Keeping them would have
  preserved assertions on a view no person can reach.
- **Keep the old color names as aliases (rejected).** Aliases let the surfaces migrate one at a time, but once every
  surface moved they hid which role a color served. The neon identifiers were removed rather than left as synonyms.

## Implementation notes

- The design promised an `m rounds` control, but `orchestrate.Draft` has a rounds getter and no setter. The Launchpad
  footer never advertises the key, so the omission is quiet rather than a dead binding.
- The design's report table named a `time` column. `orchestrate.ReportModel` carries no timing, so the fourth column is
  the existing `SHARE` bar.
- The design said customizer cells matching the run default read `default`. Comparing every phase against one run-wide
  cadence marked untouched rows as overrides, so cadence compares against the most common phase cadence, and a
  non-planning one-phase run compares against the selected preset instead.
- The design's strip sketch showed only slot, model, and status. The shipped rows add a quiet detail column so worker
  step, phase context, usage, reviewer verdicts, and issues stay visible after the card bodies were removed.
- In the hosted layout, the separate verification block above the Event Log is gone. The strip's verify row and failure
  tails carry that detail instead; the full `verifyGateBlock` remains for the non-hosted Live Inspector.
- The `Status` landing row was unspecified in the design. It summarizes commit count, grouping, and signature state on
  the ready and signing screens, and reads `merged` once landed.
- Limits a user or maintainer will hit:
  - Landing action rows can overflow below roughly 32 columns; the layout is tested down to 60.
  - On a very tight height budget the `AGENTS` strip trims agent rows before verify and gate rows and may show only its
    header. It clips no lines, but rows can disappear.
  - The report uses a fixed reading width, so long model names truncate at 40 cells regardless of terminal size.
  - A catalog without display names shows raw model ids or tiers in the strip instead of friendly names.

## Follow-ups

- Add `orchestrate.Draft.SetMaxRounds` and expose an `m rounds` control in the Launchpad footer and Phase Customizer,
  then remove the deferred-control note from the design record.
- Add a `Draft` helper that resets the planned final gate, so the Phase Customizer stops rebuilding a fresh `Draft` on
  every render to compute its baseline.
- Keep landing action rows inside the terminal below 32 columns by lowering the label floor or wrapping the row.
- Give the `AGENTS` strip a minimum row budget or a compact fallback so verify and gate rows survive very short
  terminals instead of being clipped after the agent rows.
- Thread terminal width into `RenderRunReport` so its model table and issue rows can size to the screen instead of a
  fixed cap.
- Fall back to a friendly name when the catalog has no display name for a model, rather than printing the raw id.
