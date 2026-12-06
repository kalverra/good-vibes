# Phase 3 fix handoff

## Done

- `renderMasterPane` and `renderCompact` now reserve the AGENTS strip's fixed rows (header, verify row, failure tails, gate row) before the plan and lanes spend the column, so a failing check cannot be clipped off a short terminal.
- `renderAgentStrip` keeps the verify and gate rows first, then failure tail lines, then the header, and folds hidden agent rows into `+N more`; the verify row now carries the check log pointer the old Verification Gate block showed.
- Deleted the pass-through `agentRosterRole` wrapper and call `agentLabel` directly from the column measurement and row renderer.
- Tests render the roster once and assert the sparkline, `[✔]`, `[✗]`, and `3 issues` on their own rows; hosted and master-detail layout tests anchor on the `AGENTS`, `─ verify`, and `Σ gate` rows instead of bare substrings.
- Added `TestDashboardVerifyFailureSurvivesTightRowBudget` at 80x20 and short hosted height, plus `TestDashboardAgentStripRespectsRowBudget` for limits 1, 3, 4, and 5; renamed the cost-precision test and its `cards` variable to roster wording.

## Deviations

- At very tight limits the strip drops the `AGENTS` header before the verify row, failure tail, and gate row. The design only requires the gate and failure detail to survive, and the header is the cheapest row to lose.

## Open issues

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen.

## Next-phase notes

- `agentStripMinRows` is the single source of the strip's reserved height. Add any new fixed roster row there or the compact and master panes will trim it away first.
- A large failure tail can starve the plan and lanes on purpose. If that becomes too aggressive, cap `agentStripMinRows` above the first tail line rather than removing the reservation.
- The verify row's log pointer comes from the first check with a log path; do not repeat it per check without also widening the row budget.

## Commit

fix(tui): reserve roster rows for verify tails

Keep the verify row, its failure tail, and the gate row visible when a short terminal has to trim the dashboard. The roster strip now sacrifices agent rows and the header instead of hiding a failing check behind the plan.
