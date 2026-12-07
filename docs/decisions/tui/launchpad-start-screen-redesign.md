---
id: adr-launchpad-start-screen-redesign
title: Fix start screen role display and show full phase plan, models, and resume progress
type: decision
summary: Fix the start screen's misleading worker and reviewer rows, remove its narrow width cap so model names never truncate, and replace verbose next-task text with a clear inline schedule of phases, models, review timing, and resume stats.
area: tui
touched:
    - internal/cli
    - internal/tui
related:
    - implement-sessions
closed: "2026-12-07"
---

# Fix start screen role display and show full phase plan, models, and resume progress

## Context

The `implement` start screen (Launchpad) currently hides or contradicts the most important facts a person needs before
starting or resuming a run:

```mermaid
flowchart TD
  CAP["Tight width cap (~76 cols)"] --> CUT["Header slug & Pair summary truncate<br/>('implement-dashboard-redes...', 'review claude · Clau...')"]
  PAIR["Preset: Pair: flash selected"] --> BUG["Worker: none · Reviewers: no review<br/>(contradicts the selected pair)"]
  CAD["Cadence: custom"] --> OPAQUE["No visibility into which phases review per phase<br/>vs defer to final gate, or what final gate runs"]
  NEXT["Next up: 2 lines of truncated task markdown"] --> NOISE["Spends vertical space on task prose<br/>instead of the phase plan or resume history"]
```

- **Contradictory role display.** When a `Pair` preset is selected, the summary banner names its build and review models
  while the `Worker` and `Reviewers` rows directly underneath display `none` and `no review` (`verify still runs`),
  making it look like nothing will work or review.
- **Truncated model names and narrow framing.** The Launchpad caps its content width tightly even on wide terminals,
  chopping off the change slug and the reviewer's model name—the single most important piece of configuration on the
  screen.
- **Opaque review plan.** Showing `Cadence: custom` does not explain whether each phase is reviewed independently,
  deferred to the final gate, or reviewed with a different model, forcing the person to press `p` just to see what will
  happen.
- **Missing resume context and noisy next-task prose.** Fresh runs spend two lines on truncated raw task markdown
  (`Next up: [ ] Extend ...`) instead of showing the phase schedule, while resumed runs do not summarize which phases
  already completed or what they cost and how long they took.

## Goals and non-goals

**Why now:** People start every orchestrated run through this screen. Fixing the misleading `none`/`no review` state,
showing untruncated model names, and putting the phase-by-phase plan and resume history front and center makes the
decision to press Enter confident instead of guesswork.

**Goals:**

- **Show accurate, untruncated models and roles.** Ensure `Worker`, `Reviewers`, and `Final gate` always reflect the
  active preset or pair's resolved harness and full model names—never `none` or `no review` when a pair supplies them.
- **Make the phase and review plan obvious at a glance.** Show a compact inline **Plan** table right on the start
  screen: every phase that will run, its ratings, its worker model, its review timing (`final gate` vs `per phase` vs
  `per task`) and reviewer model, plus an explicit **Final gate** row so differences between phase review and final
  review are unmistakable.
- **Show completed progress on resume.** When resuming an existing run, display completed phases with their status,
  duration, and cost/stats (plus run totals so far), alongside the remaining phases and where execution will resume.
- **Remove verbose next-task prose on fresh runs.** Drop the `Next up` full task text when starting a new run; keep a
  concise resume pointer only when resuming a stopped run.
- **Use available terminal width.** Relax the narrow width cap so model names, phase titles, and columns expand cleanly
  to fit the terminal while still degrading gracefully on narrow screens.

**Non-goals:**

- Changing start-plan or resume-plan resolution rules, pair selection logic, or review cadence suggestions.
- Removing the Phase Customizer (`p`) or Model Picker (`w`/`r`) sub-views; they remain the editing controls for
  per-phase overrides.
- Changing the live `implement` dashboard (covered separately in `implement-dashboard-redesign`).

## Decision

### Before

```mermaid
flowchart TD
  B1["Header (narrow cap: slug cut off)"]
  B2["Pair summary line (reviewer model cut off)"]
  B3["Controls: Preset · Worker ('none') · Reviewers ('no review') · Cadence ('custom')"]
  B4["Next up: truncated task markdown"]
  B5["Phase Customizer (hidden behind 'p')"]
  B1 --> B2 --> B3 --> B4
  B3 -. "press p" .-> B5
```

### After

```mermaid
flowchart TD
  A1["Header (uses available width: full slug · phases · ratings · rounds)"]:::new
  A2["Controls: Preset · Resolved Worker · Resolved Reviewers · Cadence · Rounds<br/>(full model names, no stale 'none')"]:::new
  A3["Inline Phase Schedule:<br/>P1..Pn (state/ratings · worker · review cadence & model)<br/>+ Final gate row (worker · reviewer · docs pass)"]:::new
  A4["On Resume: completed phases with ✓/✗, duration, cost + resume point"]:::new
  A5["Phase Customizer ('p') & Model Picker ('w'/'r') for edits"]
  A1 --> A2 --> A3
  A3 -. "resume" .-> A4
  A2 -. "edit" .-> A5

  classDef new fill:#d4f4dd,stroke:#2a7
```

Fix the Launchpad's role state synchronization so selecting a pair or preset always populates the displayed worker and
reviewer rows with full model names, expand the start screen's width budget so model names and columns use the available
terminal space, and replace the verbose `Next up` task excerpt with an inline phase-and-final-gate schedule (including
completed phase results, durations, and costs when resuming).

This beats only fixing the `none` bug while leaving the phase schedule hidden behind `p` because a run with mixed
suggested cadences (such as Phase 1 deferred to the final gate and Phases 2–3 reviewed per phase) is inherently
ambiguous when summarized as `Cadence: custom`. Showing the compact phase table directly on the Launchpad answers "what
models run when, doing what job, and what already ran on resume" in one glance while keeping `p` for editing overrides.

- **Complexity: medium** — fixing pair-to-launchpad role synchronization, threading resume phase stats from the run view
  into the start screen, and rendering a responsive inline phase schedule without breaking existing Launchpad,
  Customizer, and Model Picker transitions requires coordinating state across the start screen and CLI resume wiring.
- **Risk: medium** — regressions in preset/pair resolution or keybindings affect how runs launch and resume, and visual
  truncation/layout quality is only partially verified by string and model-frame tests, though no run state or git
  history is mutated before confirmation.

## Overview

The Launchpad now shows the run it is about to execute instead of hiding it. Role rows resolve to what the pair, style,
and final gate will actually run; the screen uses the terminal's width; and an inline schedule replaces the fresh-run
task excerpt.

```mermaid
flowchart TB
  subgraph Before
    direction TB
    B1["88-column cap:<br/>slug and reviewer model truncated"]
    B2["Pair selected, but Worker reads none<br/>and Reviewers reads no review"]
    B3["Cadence: custom hides which phases<br/>review per phase vs at the gate"]
    B4["Fresh run spends two lines<br/>on raw task markdown"]
    B1 --> B2 --> B3 --> B4
  end
  subgraph After
    direction TB
    A1["Up to 140 columns:<br/>full slug and friendly model names"]
    A2["Worker and Reviewers resolved across<br/>pair, style, and final gate"]
    A3["Inline schedule: every phase's worker,<br/>ratings or result, and review timing,<br/>plus an explicit Final gate row"]
    A4["Resume adds Resume at and Progress lines;<br/>finished phases fold behind a quiet count"]
    A1 --> A2 --> A3 --> A4
  end
```

## Consequences

- **Easier:** see what will run, on which model, and where review happens without opening the Phase Customizer.
- **Easier:** trust the role rows. A Pair preset no longer shows `none`/`no review`, and mixed cadences name the
  reviewers later phases use.
- **Easier:** decide whether to resume. Completed phases show status, duration, and spend, with run totals and a single
  resume pointer above the plan.
- **Easier:** read long change slugs and full friendly model names on standard and wide terminals.
- **Harder:** the start screen now has a height budget. A new header, control, or footer line needs its reserve constant
  and comment updated, and the fold tests assert the frame still fits the window.
- **Harder:** `renderLaunchpadPlan` and its helpers are the largest new surface in `internal/tui/form.go`, so layout
  changes carry more test burden than before.
- **Revisit:** the fixed chrome reserve and the single-reader-list summary are approximations that hold for today's
  screens, not guarantees.

## Alternatives considered

- **Fix only the `none` bug and leave the schedule behind `p`.** Rejected: `Cadence: custom` still would not say which
  phases review per phase or at the gate, so the main ambiguity would survive.
- **Summarize cadence in text, such as `1 final, 2 per phase`.** Rejected: a count does not name the phases, the worker
  models, or the reviewer models. The inline table answers all three in one glance.
- **Show raw model IDs instead of friendly names.** Rejected: friendly names scan better, and the 140-column ceiling
  lets them fit without truncation.
- **Resolve roles for display only.** Rejected during implementation: a phase entry with an empty worker would fail
  `Draft.Result` validation or normalize to the catalog's first harness, so the committed `Selection` would contradict
  the rows. The draft roster is repaired through the same pair fill the display uses.
- **Remove the pair summary line entirely.** The design called for removal, but the kept implementation retains the
  preset name, source badge, and ranking reason because no other surface shows the badge or reason. Only the duplicated
  worker and reviewer models were dropped.

## Implementation notes

- The plan assumed display-only role resolution. In practice the refresh had to repair the draft roster as well, which
  means committing a pair writes its worker and reviewers into partial phase entries. `resolveLineup` fills from the
  pair before normalization runs.
- The design named `runview.Load` and `runview.Build`; only `Load` exists, so the resume preview uses `Load`.
- A resumed run whose saved view cannot be read falls back to cursor-based markers: the screen still opens, but shows no
  phase durations or spend. Only run task counts come from the brief.
- The plan budget reserves a fixed set of chrome lines. An unusually tall header, such as many pair warnings on a short
  terminal, can still push the footer off screen.
- When phases truly use different reviewer lists, the summary row shows the first non-empty list plus an override count.
  The inline schedule shows each phase's own review timing.
- Rounding is deliberate: "active time" and phase durations use whole minutes (`42m`), not the dashboard's `42m0s`.
- Narrow terminals keep working below 80 columns by dropping ratings and the pair reason before shortening model names.
  Other prose screens keep the 88-column cap and the Phase Customizer keeps 96.
- The pair style fallback is display-only. A saved phase with an empty worker and no pair still fails `Roles.Validate`
  on submit, which is pre-existing behavior.

## Follow-ups

- Update the Launchpad paragraph in `docs/reference/config.md`: it still says the screen shows "a `Next up` preview",
  but `Next up` is now resume-only and the fresh screen shows the inline schedule.
- Make `launchpadPlanBudget` measure the actual rendered header, controls, and footer instead of reserving a fixed 13
  lines, so a tall header cannot push `esc cancel` off a short terminal.
- Show every distinct reviewer list on the schedule when phases genuinely differ, replacing the first-list-plus-count
  summary on the `Reviewers` row.
- Widen the Phase Customizer to the same 140-column ceiling so long model names fit there without truncation.
- Repair or reject an empty-worker saved phase before submit, so the style fallback cannot display a lineup that
  `Roles.Validate` refuses.
