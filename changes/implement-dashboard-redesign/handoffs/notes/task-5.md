## Done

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

- The Event Log stays a tail rather than gaining a scroll offset. The design's "scrollable/tailed" wording left scroll
  keys unspecified, and the existing log had no scroll model.
- The compact footer hides `l log` until the log is open, matching the old rule that kept the nearest hint line plain;
  the key still works, and `l status` shows while the log is up.
- `l` swaps the whole hosted body rather than keeping Cost & Stats beside the log, matching the design's "swaps the
  body" wording and giving the log full width.

## Open issues

- The Usage pane's per-model rows showed raw model IDs; Cost & Stats continues to show parsed friendly names instead.
  No run path reads the removed pane.
- Focus Mode has no log pane; users must return to Overview with `esc` first.
- The compact layout still reserves drawer rows in `compactLayout` even when hosted mode draws no drawer. The rows go
  unused; they do not clip the frame.

## Next-phase notes

- None. This is the last task in the change.
- If a later change adds log scrolling, the log body is `renderLogBody(width, height)` and the toggle seam is
  `renderStatusPane` plus the `logPane` branch in `renderCompact`.

## Commit

feat(tui): put the Event Log behind the l toggle

The default dashboard now leaves the log out of the status stack, so the
plan, components, review issues, and cost tables get the space. Pressing l
brings the full log back, and the alert strip keeps warnings and holds
visible on both views.
