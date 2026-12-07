# Phase 3: Phase 3: Always-visible cost & stats, responsive layout, and log toggle

## Done

### Task 4: Promote multi-level Cost & Stats (`renderStats`: totals, token split, by role, by…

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

### Task 5: Move the Event Log behind the `l` toggle (updating `DashboardKeys` in…

- Replaced `usagePane` with `logPane` bound to `l`. The default status view no longer draws an Event Log tail or a
  Usage pane; pressing `l` swaps the status body (or the headless left pane) for the full Event Log and `l` again or
  `esc` returns. Focus Mode ignores the key, and entering Focus Mode closes the log.
- Removed the old Usage pane and `renderUsage`, now that Cost & Stats is always on the primary view. The compact drawer
  keeps the Live Inspector and no longer spends rows on activity; hosted compact frames have no drawer.
- Kept the alert strip above the log view, so a warning, hold, or conflict forecast stays visible while the Event Log
  is open.
- Updated `DashboardKeys` and the footer hints to `l log` / `l status`, and refreshed `GLOSSARY.md`,
  `docs/guides/herdr.md`, the `implement` reference prose, and the generated `commands.md` and `config.md` entries.
- Added frame tests for the log toggle at 120×30 and 80×24, compact and Focus Mode behavior, `esc` closing the log,
  the alert strip in the log view, and the By Stage table after the Usage pane removal.

## Deviations

### Task 4

- The stats band appears once the run view records usage. Before that the header keeps the run totals and a wide hosted
  pane falls back to one full-width column instead of drawing an empty right pane.
- The old `u` Usage pane and `renderUsage` stay in place. Task 5 replaces that path with the Event Log toggle, so this
  task only promotes stats onto the default view.
- By Role lists the worker first, then reviewers, then other roles alphabetically, matching the design's example order.
- Stats spend whatever height the plan and lanes leave behind. On very short terminals that is only the totals and
  token split, with the tables appearing as rows become available.

### Task 5

- The Event Log stays a tail rather than gaining a scroll offset. The design's "scrollable/tailed" wording left scroll
  keys unspecified, and the existing log had no scroll model.
- The compact footer hides `l log` until the log is open, matching the old rule that kept the nearest hint line plain;
  the key still works, and `l status` shows while the log is up.
- `l` swaps the whole hosted body rather than keeping Cost & Stats beside the log, matching the design's "swaps the
  body" wording and giving the log full width.

## Open issues

### Task 4

- The Event Log still takes the bottom of the medium layout and the bottom of the wide hosted left column. Task 5's
  `l` toggle should reclaim that space; `renderStats` will then get more of the height budget.
- Stats and `renderUsage` now render the same breakdown in two places until the old `u` key goes away.
- The wide split engages only when stats are non-empty; a run with no usage keeps a single full-width column.

### Task 5

- The Usage pane's per-model rows showed raw model IDs; Cost & Stats continues to show parsed friendly names instead.
  No run path reads the removed pane.
- Focus Mode has no log pane; users must return to Overview with `esc` first.
- The compact layout still reserves drawer rows in `compactLayout` even when hosted mode draws no drawer. The rows go
  unused; they do not clip the frame.

## Next-phase notes

### Task 4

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

### Task 5

- None. This is the last task in the change.
- If a later change adds log scrolling, the log body is `renderLogBody(width, height)` and the toggle seam is
  `renderStatusPane` plus the `logPane` branch in `renderCompact`.

## Files touched

- `GLOSSARY.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/reference.go`
- `internal/config/defaults.toml`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/keys.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: gv-fix 300ms, lint 4.6s, markdown 0s, test 1m9.6s, test-runs 1m32.5s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
