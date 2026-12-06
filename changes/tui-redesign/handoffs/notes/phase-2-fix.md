# Phase 2 fix handoff

## Done

- `esc` in the Phase Customizer now saves the current row, restores the change's current phase, and calls `initScope`, so the Launchpad returns to the run (or the resume's final gate) with `runRoles` reloaded. `w`/`r`/`a`/`d` edit the run lineup again instead of the last table row.
- `t` now cycles the team count and wraps to one after the widest group; `t` shares one key case with `=`/`+`, and `-` still stops at one.
- Deleted the unreachable `focusHeader` pane: its `handleKey` left/right and `+`/`-` branches, `focusOrder` entry, `enter` case, `escape` start-screen case, and the pair-opens-on-header assignment are gone.
- Extracted `overrideCell` for the four accented `*` cells and `openEditor` for the provisional-reviewer branch shared by the Launchpad and the Phase Customizer.
- `renderCustomizerTable` now computes the run baseline and the planned final gate once per render and passes them down, instead of rescanning every phase per row and replanning the gate per cell.
- Tests now assert the post-`esc` scope, current phase, Cadence row, and run-wide `w` edit after a phase row and after the gate row, keep a gate resume on the gate across a customizer round trip, and cover `t` wrapping, `-` stopping at one, and the resulting `Selection.Teams`.

## Deviations

None.

## Open issues

- The planned final-gate baseline is still rebuilt from a fresh `Draft` once per render. A `Draft` gate-reset helper would remove the remaining replan.
- `m rounds` still has no `orchestrate.Draft` setter, so neither the Launchpad nor the Phase Customizer shows a rounds control.
- The `PickForPhase` boundary picker still uses the old card layout; it was deferred from task 2 and remains a docs/close-out item.

## Next-phase notes

- The start screen has no header focus state left. Only `focusAgents` and `focusPhases` remain, and they are used by the boundary picker; the Launchpad reads a single run scope.
- Team count cycling wraps upward; do not describe the count as clamped at the widest group in the dashboard footer or docs.
- The customizer `esc` path is the only place that resets start-screen scope outside construction, so reuse `initScope` rather than copying its branches.

## Commit

fix(tui): reset launchpad scope after customizer

Return the Launchpad to the run-wide assignment when the phase table closes, so the worker and reviewer keys keep editing every phase instead of the last selected row. Team cycling now wraps at the widest group and the dead header focus state is removed.
