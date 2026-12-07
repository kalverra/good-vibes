# Task 2: Open agent panes on demand and close them on hide

## Done

- `Grid.Show` now opens a pane on first activation, splitting `Wall.RunPane` `"right"` and stacking concurrent agents `"down"` from the last open pane.
- `Show` reuses a role's open pane for a warm-spare or replacement terminal, snapshots focus before `terminal.show`, restores it after, and memoizes each visible terminal.
- A first split retries once after re-locating the run pane when the saved `RunPane` is stale; `maxWallSlots` caps concurrent visible agents at 6.
- Added `Grid.Hide` and `Grid.Close`: they detach with `terminal.show {pane}`, kill only the ephemeral `gv.role=slot` placeholder, drop the slot, and persist the wall.
- `Release` now closes the role's pane, and the unused static shape/repair helpers and their tests are gone.

## Deviations

- The design says the first split retries after re-locating a stale `RunPane`. The grid resolves the run terminal from `WallOptions.Terminal` or `HC_TERMINAL_ID` in `Environ`, since `ensureWall` does not pass a terminal into `NewGrid`.
- `Grid.Show` errors no longer disable the grid unless `herdr-app` is missing. A failed split or show cleans up any new placeholder and warns through the existing caller, leaving later activations free to retry.

## Open issues

- Nothing calls `Grid.Hide` or `Grid.Close` from the turn lifecycle yet, so panes stay open after a turn until Phase 2 wires `coreHost.hide`, `roleAdapter.finish`/`Answered`, and the clean-finish path. `Release` does close a retired role's pane.
- `internal/orchestrate/retire_internal_test.go` now models dynamic panes: retiring a role closes its pane and a later activation opens a fresh pane instead of reusing a static empty slot.
- `docs/guides/herdr.md` still describes the placeholder-slot wall; Task 3 updates it.

## Next-phase notes

- Wire `coreHost.hide` to `Grid.Hide`, call it from `roleAdapter.finish` and `Answered` when the turn settles without `statusBlocked`, and call `Grid.Close` on a clean run finish.
- Keep the `shown` memo in sync on swaps: `Slot.Terminal` is the placeholder address, while `shown[role]` is the live agent currently displayed in that pane.
- A blocked turn should leave its pane open; do not hide on `statusBlocked`, and hide once `Answered` settles cleanly.

## Commit

feat(runner): Open and close agent panes per turn

Pre-sized placeholder panes forced shape repair and left empty panes beside the run. Opening a pane only while an agent is active matches the dashboard, and detaching before closing the placeholder lets the conversation survive as a hidden sub-agent.
