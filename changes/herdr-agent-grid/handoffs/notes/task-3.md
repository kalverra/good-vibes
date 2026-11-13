# Task 3

## Done

- Added closed-pane recovery to `Grid.Show` in `internal/runner/grid.go`: when `terminal.show` fails, `Grid` probes `herdr-app ls` for live panes, clears any dead slots and their `shown` memo entries, rebuilds the target slot by splitting a live neighbor, labels the new placeholder, shows the agent, and saves the updated `Wall`.
- Added fallback to sub-agents when no slot is live or `herdr-app` is missing (`exec.ErrNotFound`): `Grid.Show` disables the grid, clears `Wall.Slots` and saves, and returns the error so `Runner` warns once and continues the run without stopping.
- Added an `exec.LookPath("herdr-app")` check in `OpenWall` (`internal/runner/wall.go`) when `AppCommand` is nil so missing `herdr-app` fails immediately before starting slot 0.
- Added unit tests in `internal/runner/grid_test.go` and `internal/runner/wall_test.go` covering closed-pane rebuilds (including slot 0 from a live neighbor), closed-tab warn-once fallback, and missing `herdr-app` in both `OpenWall` and `Grid.Show`.

## Deviations

- `Grid.Show` checks live panes via `herdr-app ls` instead of `hc get` on each slot's placeholder terminal, because `herdr-app ls` directly reports whether `herdr-app` is reachable and which panes exist in the window without requiring `hc` calls during `Grid` recovery.
- Added `liveNeighbor` to fall back to a forward live slot when `splitNeighbor` finds no live predecessor (for example, when slot 0 is closed while slot 1 is still open).

## Open issues

- `Grid.Release` and `Runner.Retire` (next task) are not yet implemented.

## Next-phase notes

- `Grid` now tracks `disabled bool` and clears `wall.Slots` when disabled; `Grid.Release` should be a safe no-op when `g == nil || g.disabled`.
