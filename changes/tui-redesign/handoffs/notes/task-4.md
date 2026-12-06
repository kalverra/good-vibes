# Task 4 handoff

## Done

- The dashboard header now uses the shared `renderHeaderBar`: `Implement  <slug> · <profile>` on the left and `<done>/<total> tasks · <cost> · <elapsed>` on the right above one divider.
- Replaced the boxed agent, verify, and gate cards with a one-line-per-row `AGENTS` strip. Rows align the slot, model, quiet detail, and status, and keep the `▸` cursor, pinned `★`, verify check line, failed-check tails, and gate consensus visible.
- Hosted runs use the same header, strip, and footer in a single column capped at 96 columns.
- Live Inspector tool badges are now uniform muted `read` / `edit` / `run` labels so failures and passes carry the color.
- The footer uses plain `renderFooterHints` key hints instead of boxed pills across Overview, Focus, Compact, and Hosted modes, and dashboard tests were updated for the new layout.

## Deviations

- The design example shows only slot, model, and status per row. The strip also carries a quiet detail column (worker step/phase context/usage, reviewer verdict pills/issues) so telemetry that used to live in card bodies stays visible on one line.
- The hosted layout no longer draws the separate `verifyGateBlock` above the Event Log; the strip's verify row and failure tails replace it. The Live Inspector still renders `verifyGateBlock` for non-hosted runs.
- `keyPillStyle`, `focusStyle`, and `idleStyle` were removed from `styles.go` once the last card and footer users were gone. The unused `colorRed` alias was removed too.

## Open issues

- When the height budget is very tight, the compact strip trims agent rows before the gate rows and may show only the `AGENTS` header. It never clips lines, but a few rows can disappear on short terminals.
- `agentRosterModel` resolves through the catalog and falls back to the raw model id or tier. Catalogs without display names show ids rather than friendly names.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen from earlier phases. That docs pass is still open.

## Next-phase notes

- The landing screen and report can reuse `renderHeaderBar`, `renderFooterHints`, `statusStyle`, and `riskStyle`; the dashboard uses them now.
- The roster strip is built from `renderAgents`, `renderCompactAgents`, and `renderAgentStrip`. Keep it start-screen-independent.
- `verifyGateBlock` remains the full verification detail view for the Live Inspector; do not remove it when touching the strip.

## Commit

refactor(tui): compact roster and calm footer

Replace the tall card grid with one aligned line per agent so the plan and activity log keep their room on half-screen terminals. Plain key hints and uniform tool labels leave color for status and risk instead of decoration.
