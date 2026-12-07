# Close-out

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
- **Harder:** the start screen now has a height budget. A new header, control, or footer line needs its reserve
  constant and comment updated, and the fold tests assert the frame still fits the window.
- **Harder:** `renderLaunchpadPlan` and its helpers are the largest new surface in `internal/tui/form.go`, so layout
  changes carry more test burden than before.
- **Revisit:** the fixed chrome reserve and the single-reader-list summary are approximations that hold for today's
  screens, not guarantees.

## Alternatives considered

- **Fix only the `none` bug and leave the schedule behind `p`.** Rejected: `Cadence: custom` still would not say which
  phases review per phase or at the gate, so the main ambiguity would survive.
- **Summarize cadence in text, such as `1 final, 2 per phase`.** Rejected: a count does not name the phases, the
  worker models, or the reviewer models. The inline table answers all three in one glance.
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
- A resumed run whose saved view cannot be read falls back to cursor-based markers: the screen still opens, but shows
  no phase durations or spend. Only run task counts come from the brief.
- The plan budget reserves a fixed set of chrome lines. An unusually tall header, such as many pair warnings on a short
  terminal, can still push the footer off screen.
- When phases truly use different reviewer lists, the summary row shows the first non-empty list plus an override
  count. The inline schedule shows each phase's own review timing.
- Rounding is deliberate: "active time" and phase durations use whole minutes (`42m`), not the dashboard's `42m0s`.
- Narrow terminals keep working below 80 columns by dropping ratings and the pair reason before shortening model names.
  Other prose screens keep the 88-column cap and the Phase Customizer keeps 96.
- The pair style fallback is display-only. A saved phase with an empty worker and no pair still fails `Roles.Validate` on
  submit, which is pre-existing behavior.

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
