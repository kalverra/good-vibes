---
id: adr-tui-redesign
title: Redesign TUI visual system and start screen flow
type: decision
summary: Unify the terminal UI around a calm monochrome-plus-accent palette, replace the start screen's split layout with a launchpad-first flow, and simplify the dashboard, landing screen, and end-of-run report.
area: tui
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/tui
related:
    - commands
    - config
    - configuration
    - glossary
    - herdr
    - implement-sessions
replaces:
    - adr-tui-implement-view
closed: "2026-12-06"
---

# Redesign TUI visual system and start screen flow

## Context

The terminal UI has grown busy and hard to scan across its four surfaces: the start screen, the live dashboard, the
landing screen, and the end-of-run report.

- **No visual hierarchy.** The shared palette uses four saturated colors at once (hot pink titles and selections,
  electric cyan labels and borders, neon green badges, and bright yellow badges). Everything shouts at the same volume.
- **Repeated defaults on the start screen.** The two-column master-detail start screen repeats the default pair's worker
  and reviewer on every phase row, wraps dot-separated prose strings that truncate on narrow widths, and shows model
  pricing and speed beside the phase list even when a person only wants to confirm a pair and start.
- **Box clutter in the dashboard.** Multi-line rounded borders around every agent card eat vertical space and split
  attention from the plan and live output, while multi-color tool badges add noise to the stream.
- **Inconsistent framing.** Each surface uses its own header layout, key-hint style, and spacing, so moving from the
  start screen to the dashboard to the landing screen feels like three different tools.

## Goals and non-goals

**Goals:**

- Establish one calm visual language across all four TUI surfaces: default foreground plus two grays, one accent color
  for focus and overrides, muted semantic colors strictly for status and risk, thin horizontal/vertical dividers instead
  of nested boxes, and one-line aligned rows.
- Redesign the start screen around the 90% case: a single-column launchpad that shows the pair, worker, reviewer, and
  review cadence once, with one-key access to a phase customizer table (the 10% case) and a focused model picker modal
  where cost, provider, IQ, and speed live.
- Compact the live dashboard's agent roster from boxed cards into a one-line-per-agent strip and tone down live log
  badges and footer hints, while preserving Overview, Focus, and hosted dashboard modes.
- Align the landing screen and end-of-run report to the same header, column alignment, and key-hint grammar.
- Look balanced at both full-screen and half-screen terminal widths by capping single-column views to a comfortable
  reading width.

**Non-goals:**

- Changing orchestration logic, start plans, resume plans, review cadence rules, or run state schemas.
- Changing Herdr desktop panel rendering or the JSON status feed.
- Removing any existing start-screen capability (pairs, profiles, single session, per-phase worker/reviewer overrides,
  final gate editing, team count, or resume preview).

## Decision

### Before

```mermaid
flowchart LR
  PALETTE[4-color neon palette + nested boxes] --> START[Start screen:<br/>2-pane master-detail<br/>repeating defaults per phase]
  PALETTE --> DASH[Dashboard:<br/>6-line boxed agent cards +<br/>neon tool badges + pill footer]
  PALETTE --> LAND[Landing screen:<br/>pink/cyan headers +<br/>duplicate inline hints]
  PALETTE --> REP[End-of-run report:<br/>pink slug + dense stats]
```

### After

```mermaid
flowchart LR
  SYS[Unified visual system:<br/>monochrome + 1 accent +<br/>thin dividers + 1-line rows] --> LP[Start screen Launchpad:<br/>pair, worker, reviewer, cadence]
  LP -->|customize phases| PHASES[Phase Customizer table:<br/>shows overrides only]
  LP -->|pick model| PICK[Model Picker modal:<br/>cost, IQ, speed]
  PHASES -->|pick model| PICK
  SYS --> DASH2[Dashboard:<br/>1-line agent strip +<br/>calm log badges + plain footer]
  SYS --> LAND2[Landing screen:<br/>shared header + aligned actions]
  SYS --> REP2[End-of-run report:<br/>aligned columns + calm palette]
```

Adopt a shared visual system across the TUI and replace the start screen's always-split layout with a progressive
disclosure flow: a single-column launchpad first, an on-demand phase customizer table, and a model picker modal.

This beats tuning the existing two-pane start screen because the split layout forces per-phase detail onto every run,
creates dead space on wide terminals while truncating phase rows on half-screen terminals, and repeats defaults across
every row. Moving to a launchpad matches how people actually start runs—picking one worker and one reviewer cadence most
of the time—while keeping per-phase customization one keypress away.

- **Complexity: medium** — redesigning the start screen into three coordinated sub-views (launchpad, phase customizer,
  model picker) while preserving all start-plan, resume-plan, and per-phase roster contracts requires holding keymaps,
  focus transitions, and rendering invariants across multiple TUI surfaces.
- **Risk: medium** — TUI rendering regressions or broken keybindings disrupt interactive workflows, and visual layout
  quality is only partially verified by automated string and behavior tests, though no persistent run state or git
  history is at risk.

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
- **Harder:** More view states now need their keymaps and transitions held together, and reopening the Launchpad after a
  customizer round trip depends on the single `initScope` reset path.
- **Harder:** The customizer compares each cell with a run baseline that it rebuilds on every render, so rendering and
  reset logic are coupled to orchestration defaults.
- **Harder:** The end-of-run report has no terminal width, so its reading width is fixed rather than measured.
- **Revisit:** Whether to expose a round-budget control. The design promised `m rounds`, but `orchestrate.Draft` still
  has no rounds setter.
- **Revisit:** The `AGENTS` strip on very short terminals, where agent rows can be trimmed down to the header alone.

## Alternatives considered

- **Keep the two-pane start screen and only calm the colors (rejected).** It still repeats defaults on every phase row,
  wastes space on wide terminals, and truncates phase text on half-screen widths. The split forces per-phase detail onto
  the 90% case that only needs one worker and one reviewer cadence.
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

## Docs checked

- docs/concepts/configuration.md — still true: the fix only rewrites the boundary-picker sentence in the start-screen
  comment of `internal/config/defaults.toml` (mirrored in `config.md`). It adds or changes no key, default, layer, env
  rule, or profile rule, and the doc covers only those. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — updated
