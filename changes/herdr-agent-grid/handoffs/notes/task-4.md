## Done

- Added `Grid.Release(role)` in `internal/runner/grid.go` to clear the role's slot claim and `Show` memo and save the updated `Wall` (no-op when `g == nil` or `g.disabled`); `Show` already claims the lowest free slot.
- Added `Runner.Retire(ctx, role)` in `internal/runner/warm.go` (backed by `hosted` name tracking in `internal/runner/runner.go`) to discard any pending warm spare, await any background stop, stop both the base and alternate agent names, and call `Grid.Release(role)`.
- Wired role retirement in `internal/orchestrate/lane.go`, `internal/orchestrate/group.go`, and `internal/orchestrate/run.go`: `resolveRoles` retires roles dropped by a new lineup, `runPhase` calls `l.retire()` when a parallel lane finishes, and `loop` calls `l.retire()` when moving from a sequential phase into a parallel group; stop and run-finish paths never retire.
- Added unit tests in `internal/runner/grid_test.go` and `internal/orchestrate/retire_internal_test.go` covering `Grid.Release`, `Runner.Retire` (including warm spares and `SetReviewers` shrinkage), shrinking lineups, finished parallel lanes, lowest-free-slot reuse, and stop paths keeping every pane.

## Deviations

- `Runner.Retire` takes `ctx context.Context` (matching `Runner.Close`) rather than `Retire(role)` with no context, so `host.stop` and `awaitStop` honor cancellation and timeouts.
- `Runner` records `(base, alt)` agent names per role in `hosted` at `WrapWith` time so `Retire` stops the exact names even after `SetReviewers` changes the reviewer count.

## Open issues

- None.

## Next-phase notes

- None.
