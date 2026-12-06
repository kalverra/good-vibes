# Phase 3: Phase 3: Compact the live dashboard roster and calm stream styling

## Done

### Task 4: Update `internal/tui/dashboard_render.go` and `internal/tui/dashboard.go` to use the…

- The dashboard header now uses the shared `renderHeaderBar`: `Implement  <slug> · <profile>` on the left and `<done>/<total> tasks · <cost> · <elapsed>` on the right above one divider.
- Replaced the boxed agent, verify, and gate cards with a one-line-per-row `AGENTS` strip. Rows align the slot, model, quiet detail, and status, and keep the `▸` cursor, pinned `★`, verify check line, failed-check tails, and gate consensus visible.
- Hosted runs use the same header, strip, and footer in a single column capped at 96 columns.
- Live Inspector tool badges are now uniform muted `read` / `edit` / `run` labels so failures and passes carry the color.
- The footer uses plain `renderFooterHints` key hints instead of boxed pills across Overview, Focus, Compact, and Hosted modes, and dashboard tests were updated for the new layout.

### Phase review fix

- `stripGutter` and `stripGutterWidth` now build the left edge for agent, verify, and gate rows, so the five-column marker and hotkey gutter has one owner.
- Added `verifyStripRow` and `gateStripRow` test helpers that match on the role word after the gutter, and replaced every hard-coded `─    verify` / `Σ    gate` assertion with them.
- Reworded the `renderHosted` comment to name the `AGENTS` strip instead of the removed roster and verification sections.
- Updated the dashboard docs and their generated sources (`internal/cli/reference.go`, `internal/config/defaults.toml`), regenerated `commands.md` and `config.md`, and refreshed `docs/guides/herdr.md` to describe the `AGENTS` strip, muted tool labels, and plain footer.
- Collapsed `readBadgeStyle`, `editBadgeStyle`, and `bashBadgeStyle` into one `toolLabelStyle` now that every tool verb renders in the same muted style.

## Deviations

### Task 4

- The design example shows only slot, model, and status per row. The strip also carries a quiet detail column (worker step/phase context/usage, reviewer verdict pills/issues) so telemetry that used to live in card bodies stays visible on one line.
- The hosted layout no longer draws the separate `verifyGateBlock` above the Event Log; the strip's verify row and failure tails replace it. The Live Inspector still renders `verifyGateBlock` for non-hosted runs.
- `keyPillStyle`, `focusStyle`, and `idleStyle` were removed from `styles.go` once the last card and footer users were gone. The unused `colorRed` alias was removed too.

### Phase review fix

- None.

## Open issues

### Task 4

- When the height budget is very tight, the compact strip trims agent rows before the gate rows and may show only the `AGENTS` header. It never clips lines, but a few rows can disappear on short terminals.
- `agentRosterModel` resolves through the catalog and falls back to the raw model id or tier. Catalogs without display names show ids rather than friendly names.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen from earlier phases. That docs pass is still open.

### Phase review fix

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen.
- `good-vibes docs generate --check` reports the `run-state` region out of date; it is unrelated to this phase and was already stale.

## Next-phase notes

### Task 4

- The landing screen and report can reuse `renderHeaderBar`, `renderFooterHints`, `statusStyle`, and `riskStyle`; the dashboard uses them now.
- The roster strip is built from `renderAgents`, `renderCompactAgents`, and `renderAgentStrip`. Keep it start-screen-independent.
- `verifyGateBlock` remains the full verification detail view for the Live Inspector; do not remove it when touching the strip.

### Phase review fix

- `stripGutterWidth` is the single gutter for the `AGENTS` strip. Add any new strip row kind through `stripGutter` so it stays aligned with the agent, verify, and gate rows.
- `verifyStripRow` and `gateStripRow` match on the role word, not the gutter spacing, so alignment changes no longer require test edits.
- The dashboard passages in `commands.md` and `config.md` are generated from `internal/cli/reference.go` and `internal/config/defaults.toml`; edit those sources and run `good-vibes docs generate commands config`.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/reference.go`
- `internal/config/defaults.toml`
- `internal/tui/dashboard.go`
- `internal/tui/dashboard_render.go`
- `internal/tui/inline.go`
- `internal/tui/styles.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-4, phase-3-review-2, phase-3-review-1, phase-3-review-2
- Verify: verify passed: gv-fix 300ms, lint 2.2s, markdown 100ms, test 1m20.3s, test-runs 1m32.7s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 2 of 2; verify failures: 0
