# Phase 3 fix handoff

## Done

- `stripGutter` and `stripGutterWidth` now build the left edge for agent, verify, and gate rows, so the five-column marker and hotkey gutter has one owner.
- Added `verifyStripRow` and `gateStripRow` test helpers that match on the role word after the gutter, and replaced every hard-coded `─    verify` / `Σ    gate` assertion with them.
- Reworded the `renderHosted` comment to name the `AGENTS` strip instead of the removed roster and verification sections.
- Updated the dashboard docs and their generated sources (`internal/cli/reference.go`, `internal/config/defaults.toml`), regenerated `commands.md` and `config.md`, and refreshed `docs/guides/herdr.md` to describe the `AGENTS` strip, muted tool labels, and plain footer.
- Collapsed `readBadgeStyle`, `editBadgeStyle`, and `bashBadgeStyle` into one `toolLabelStyle` now that every tool verb renders in the same muted style.

## Deviations

- None.

## Open issues

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.
- `docs/concepts/implement-sessions.md` and the second half of `docs/reference/commands.md` still describe the old two-pane start screen.
- `good-vibes docs generate --check` reports the `run-state` region out of date; it is unrelated to this phase and was already stale.

## Next-phase notes

- `stripGutterWidth` is the single gutter for the `AGENTS` strip. Add any new strip row kind through `stripGutter` so it stays aligned with the agent, verify, and gate rows.
- `verifyStripRow` and `gateStripRow` match on the role word, not the gutter spacing, so alignment changes no longer require test edits.
- The dashboard passages in `commands.md` and `config.md` are generated from `internal/cli/reference.go` and `internal/config/defaults.toml`; edit those sources and run `good-vibes docs generate commands config`.

## Commit

fix(tui): unify agent strip gutter

Give the AGENTS strip one gutter helper so the agent, verify, and gate rows cannot drift apart. Document the shipped dashboard so the reference stops describing the removed agent cards and verification block.
