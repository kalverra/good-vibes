# Task 2 handoff

## Done

- `roleForm` now defaults to a single-column Launchpad with a shared header bar, preset switcher, run-wide worker, reviewer, cadence, and optional team-count rows, a two-line next-task preview, and a plain footer.
- Launchpad keys are `←/→` preset, `w` worker, `r` reviewer, `c` cadence across every phase, `t` (plus `+`/`-`) teams, `a`/`d` reviewer add/remove, `enter`/`s` start or resume, and `esc` cancel.
- Single-session and resume previews use the Launchpad; the single-session view hides reviewers, cadence, and teams. The `PickForPhase` boundary picker keeps its existing single-column card flow.
- Removed the two-pane master-detail rendering and its focus tests. Phase rows, the final gate row, and the phase window remain for the boundary picker and the upcoming customizer.
- Low ratings stay quiet through `ratingStyle`, resolving the open tone mismatch from task 1. Updated the affected tests.

## Deviations

- The design footer lists `p phases` and `m rounds`; this task binds neither. `p` belongs to the next task's Phase Customizer, and `orchestrate.Draft` has no round-budget setter. The footer names the keys that work now.
- The boundary picker still uses its existing card layout instead of the Launchpad row grammar. The task scoped it to keep working, and changing it without the customizer would leave its tests asserting a view that no longer exists.
- `renderHeader` now renders the Launchpad header block instead of the old bordered metadata box. Tests that called it were updated to the calm header.

## Open issues

- The Launchpad shows override counts but cannot edit a single phase yet; `p` and per-phase rows arrive in the next task.
- The boundary picker still shows provider, price, IQ, and speed cards, which the design keeps only in the Model Picker. A later pass should decide whether to fold it into the row grammar.
- `m rounds` has no backing `Draft` setter. Add one before exposing a rounds control.
- The old `focus`/`scopeRun` state remains for the boundary picker and final-gate edits. The Phase Customizer should reuse `scopePhase` and the roster helpers rather than adding a second selection state.

## Next-phase notes

- Reuse `renderOptionRow`, `padRight`, `roleIdentity`, `launchpadRoles`, `runCadence`, `applyRunCadence`, and `runCadenceNote` for the customizer. `cadenceDisplay` already words the Launchpad cadence values.
- `renderPhases`, `renderRoster`, and `phaseWindow` still work and are the starting point for the aligned phase table; the task expects the table to replace the row blocks.
- `openLaunchpadEditor` opens the model picker for a run-wide worker or reviewer, including the provisional first-reviewer case. The next task should restyle `roleEditor` into the aligned Model Picker without changing that entry path.
- Keep the `p` key unbound until the Phase Customizer exists so the footer never promises a dead action.

## Commit

feat(tui): add launchpad start screen

Replace the two-pane agent picker with a single-column Launchpad so the common run-wide setup fits half-screen terminals. Resume, single-session, and boundary flows keep editing the same orchestration draft through the new controls.
