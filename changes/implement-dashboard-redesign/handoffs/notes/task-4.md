## Done

- Added `renderStats`, which draws run totals, the token split and cache hit rate, and By Role, By Stage (time
  ledger), and By Model tables. Sections spend a row budget in priority order and are dropped whole when they do not
  fit, so the band never clips a total behind a partial table.
- Replaced the 96-column hosted cap with a 180-column ceiling. Hosted panes at 120 columns or wider now keep the Stage
  bar full width and split the body into a ~60% status column and a ~40% Cost & Stats column; 80–119 columns stack the
  same sections in one full-width column.
- Added the stats band to the headless Overview left column and a one-line `$cost · time · cached` summary to the
  compact frame, with `compactLayout.showStats` reserving its row before the drawer.
- Render frames no longer end in a trailing newline, so a full-height split body stays inside the terminal height.
- Added multi-viewport tests for the stats tables and their shedding, wide/medium/compact hosted frames, the 120-column
  breakpoint, the headless Overview band, and friendly model names.

## Deviations

- The stats band appears once the run view records usage. Before that the header keeps the run totals and a wide hosted
  pane falls back to one full-width column instead of drawing an empty right pane.
- The old `u` Usage pane and `renderUsage` stay in place. Task 5 replaces that path with the Event Log toggle, so this
  task only promotes stats onto the default view.
- By Role lists the worker first, then reviewers, then other roles alphabetically, matching the design's example order.
- Stats spend whatever height the plan and lanes leave behind. On very short terminals that is only the totals and
  token split, with the tables appearing as rows become available.

## Open issues

- The Event Log still takes the bottom of the medium layout and the bottom of the wide hosted left column. Task 5's
  `l` toggle should reclaim that space; `renderStats` will then get more of the height budget.
- Stats and `renderUsage` now render the same breakdown in two places until the old `u` key goes away.
- The wide split engages only when stats are non-empty; a run with no usage keeps a single full-width column.

## Next-phase notes

- For the log toggle, replace the `minBottom`/`renderActivityLimit` block in `renderStatusPane` and the drawer branch
  in `renderCompactDrawer`. The stats band is already a sibling section and needs no changes.
- The responsive seams are `hostedColumnWidths` and `renderStatusPane(width, height, withStats, withStage)`; the wide
  left column passes `false, false` so the frame can draw the Stage bar and stats separately, while medium and headless
  Overview pass through `renderMasterPane`.
- `renderCompactStats` returns the one-line summary and `compactLayout.showStats` reserves its row. Reuse both when the
  Event Log moves behind `l`.
- `hasStats` gates the band on recorded usage. The log-toggle phase can drop the Event Log reservation without touching
  that gate.
- `DashboardKeys` and the footer still advertise `u usage`. Task 5 should swap them to `l` and regenerate
  `docs/reference/commands.md`.

## Commit

feat(tui): show cost and stats band

Spend and time breakdowns lived behind the `u` key, so the widest
terminals still rendered a single capped column and hid the run's
cost shape. The primary view now shows totals, token split, and
role/stage/model tables, splitting into two columns on wide hosted
panes and shedding tables as height runs out.
