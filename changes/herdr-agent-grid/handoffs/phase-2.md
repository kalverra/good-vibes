# Phase 2: Phase 2: Recover and clean up

## Done

### Task 3: Recover from a closed pane or tab: rebuild a lost slot on the next `Show`, warn once and fall back to sub-agents when no slot is live or `herdr-app` is missing, and never stop the run. Tests cover both paths.

- Added closed-pane recovery to `Grid.Show` in `internal/runner/grid.go`: when `terminal.show` fails, `Grid` probes `herdr-app ls` for live panes, clears any dead slots and their `shown` memo entries, rebuilds the target slot by splitting a live neighbor, labels the new placeholder, shows the agent, and saves the updated `Wall`.
- Added fallback to sub-agents when no slot is live or `herdr-app` is missing (`exec.ErrNotFound`): `Grid.Show` disables the grid, clears `Wall.Slots` and saves, and returns the error so `Runner` warns once and continues the run without stopping.
- Added an `exec.LookPath("herdr-app")` check in `OpenWall` (`internal/runner/wall.go`) when `AppCommand` is nil so missing `herdr-app` fails immediately before starting slot 0.
- Added unit tests in `internal/runner/grid_test.go` and `internal/runner/wall_test.go` covering closed-pane rebuilds (including slot 0 from a live neighbor), closed-tab warn-once fallback, and missing `herdr-app` in both `OpenWall` and `Grid.Show`.

### Task 4: Release slots: add `Runner.Retire` and `Grid.Release`. Retire a lane's roles when it finishes and the roles a new lineup drops, and never on a stop path. A new role takes the lowest free slot. Tests cover a shrinking lineup, a finished parallel lane, slot reuse, and a stop that keeps every pane.

- Added `Grid.Release(role)` in `internal/runner/grid.go` to clear the role's slot claim and `Show` memo and save the updated `Wall` (no-op when `g == nil` or `g.disabled`); `Show` already claims the lowest free slot.
- Added `Runner.Retire(ctx, role)` in `internal/runner/warm.go` (backed by `hosted` name tracking in `internal/runner/runner.go`) to discard any pending warm spare, await any background stop, stop both the base and alternate agent names, and call `Grid.Release(role)`.
- Wired role retirement in `internal/orchestrate/lane.go`, `internal/orchestrate/group.go`, and `internal/orchestrate/run.go`: `resolveRoles` retires roles dropped by a new lineup, `runPhase` calls `l.retire()` when a parallel lane finishes, and `loop` calls `l.retire()` when moving from a sequential phase into a parallel group; stop and run-finish paths never retire.
- Added unit tests in `internal/runner/grid_test.go` and `internal/orchestrate/retire_internal_test.go` covering `Grid.Release`, `Runner.Retire` (including warm spares and `SetReviewers` shrinkage), shrinking lineups, finished parallel lanes, lowest-free-slot reuse, and stop paths keeping every pane.

### Task 5: Remove the panel pointer: delete `writePanelPointer`, `showsPanelPointer`, and their tests, so the dashboard runs in the app without a pointer line. Add a test that `auto` resolves to the dashboard in the app and `--ui plain` still resolves to plain.

- Removed `c.writePanelPointer(ui)`, `writePanelPointer`, and `showsPanelPointer` from `internal/cli/implement.go` so runs in the app no longer print a panel pointer line.
- Deleted `TestShowsPanelPointer` in `internal/cli/implement_internal_test.go` and `TestImplementPlainRunInsideAppPointsAtPanel` / `TestImplementPlainRunOutsideAppOmitsPanelPointer` in `internal/cli/herdr_test.go`.
- Added terminal cases to `TestResolveUI` in `internal/cli/implement_internal_test.go` verifying that `auto` resolves to `dashboard` in the app (`RunnerHerdr` on a terminal) and `--ui plain` still resolves to `plain`.
- Verified `go test ./internal/cli/...` and `golangci-lint run ./internal/cli/...` pass.

## Deviations

### Task 3

- `Grid.Show` checks live panes via `herdr-app ls` instead of `hc get` on each slot's placeholder terminal, because `herdr-app ls` directly reports whether `herdr-app` is reachable and which panes exist in the window without requiring `hc` calls during `Grid` recovery.
- Added `liveNeighbor` to fall back to a forward live slot when `splitNeighbor` finds no live predecessor (for example, when slot 0 is closed while slot 1 is still open).

### Task 4

- `Runner.Retire` takes `ctx context.Context` (matching `Runner.Close`) rather than `Retire(role)` with no context, so `host.stop` and `awaitStop` honor cancellation and timeouts.
- `Runner` records `(base, alt)` agent names per role in `hosted` at `WrapWith` time so `Retire` stops the exact names even after `SetReviewers` changes the reviewer count.

## Open issues

### Task 3

- `Grid.Release` and `Runner.Retire` (next task) are not yet implemented.

### Task 4

- None.

## Next-phase notes

### Task 3

- `Grid` now tracks `disabled bool` and clears `wall.Slots` when disabled; `Grid.Release` should be a safe no-op when `g == nil || g.disabled`.

### Task 4

- None.

## Files touched

- `internal/cli/herdr_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/retire_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/runner/grid.go`
- `internal/runner/grid_test.go`
- `internal/runner/runner.go`
- `internal/runner/wall.go`
- `internal/runner/wall_test.go`
- `internal/runner/warm.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: lint 13.5s, test 1m34.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
