# Task 2

## Done

- Added `Grid` and `Grid.Show` in `internal/runner/grid.go` with mutex-guarded slot claiming, `role -> terminal` memoization, `save` persistence on new claims, and `pane.split` down growth when all slots are taken.
- Added the `placeHost` interface and `roleAdapter.place` in `internal/runner/runner.go`, replaced `Options.Wall` with `Options.Grid`, and placed kept live agents on resume and newly adopted warm spares.
- Updated `coreHost` in `internal/runner/core.go` to implement `place`, drop `herdr.*` labels from `hc run`, place non-warm fresh agents immediately after `hc run` (before `awaitReady`), and leave warm spares unplaced until adoption.
- Updated `internal/orchestrate/wall.go`, `internal/orchestrate/run.go`, and `internal/orchestrate/lane.go` so `ensureWall` sizes the grid from the roster and active parallel lanes (`wallSlotCount`), builds one shared `Grid`, and passes it to every lane runner.
- Updated `internal/runner/core_test.go` and added `internal/runner/grid_test.go` and `internal/orchestrate/wall_test.go` covering slot claiming/memoization, replacement in the same slot, warm spare adoption, kept agents on resume, parallel lanes, a `-race` concurrency test on `Grid.Show`, and roster-based slot sizing.

## Deviations

- `placeHost.place(ctx, terminal, role)` takes the terminal address (`terminal.Address` / `agentInfo.Pane`) rather than the agent name, avoiding an extra `hc get` when `startWith` and `ensure` already have the terminal address.

## Open issues

- `Grid.Show` does not yet recover from a closed slot pane (`terminal.show` returning pane gone) or release finished lanes and dropped roles (`Grid.Release` / `Runner.Retire`); those belong to the next task.

## Next-phase notes

- `Grid` in `internal/runner/grid.go` owns `mu`, `wall`, `shown`, `app`, `hc`, `opts`, and `save`, so Task 3 can add `Grid.Release` and closed-pane rebuilds directly on `Grid`.
