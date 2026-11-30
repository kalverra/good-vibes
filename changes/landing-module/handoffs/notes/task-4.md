# Task 4 handoff

## Done

- Added `ship.Ship`, which syncs through the new `Resync` port (retrying once), falls back to the screen when the base
  keeps moving, replays the branch, runs the policy recipe, and saves `run.Ship` plus the run summary.
- Added `ship.Replay` for `pr` and aligned `Outcome` with the design shape: `State` from `Ship`, with only the fields
  cli renders for either entry.
- Replaced `recordShip`'s field copying with `result.shipState(policy, commits, now)`; `Ship` now owns saving the state.
- Deleted cli's `ship`, `shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, `replayForLanding`, and the `askLand`
  line prompt. `implement` calls `ship.Ship`, `pr` calls `ship.Replay`, and `commit --merge`/`--checkout` still call
  `ship.Land`.
- Deleted `AskLandForTest` and `ShipRecipeForTest`. The moved-base test now calls `ship.Ship` directly with `Resync`
  nil. Added fake-backed ship tests for the recipe, resync fallback, replay, and no-screen land paths.

## Deviations

- `ShipScreenForTest` and `ShipWithPublishForTest` stay in cli. The task named only `ShipRecipeForTest` and
  `AskLandForTest` for deletion, and the screen and publish wiring tests still use them. The design's `Removed` section
  lists all three; treat the last two as Phase 3 work with the cli land tests.

## Open issues

- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight` after a
  recheck. Unchanged from the previous phase.
- `MergeConflictError` still exposes its fields for the cli adapter; keep them in sync with the conflict problem.
- `ShipScreenForTest` and `ShipWithPublishForTest` remain as described under Deviations.

## Next-phase notes

- Phase 3 deletes the cli land tests and the remaining screen and publish test helpers. Map each deleted case to the
  ship fake tests in `internal/ship/ship_test.go` or the real-git adapter tests the design asks for.
- `Ship` saves state even when a screen or preflight error ends the recipe, matching the old cli behavior; a resync or
  replay failure returns before saving. `Replay` is a no-op for stopped runs, real-commit runs, and missing worktrees.
- The `Resync` port is one `orchestrate.Resync` call; `Ship` owns the two-attempt retry. A test that needs a settled
  base can pass `Resync: nil`.
- cli still derives `signed` for recipe commands from `outcome.State.Signed`, falling back to the config for `Land`.

## Commit

Move the ship recipe and replay into ship

The recipe, resync retry, replay, and saved ship state lived in cli while the landing logic had already moved to ship.
Keeping them in one module lets `implement` and `pr` share the flow, and leaves cli with only terminal checks and result
rendering.
