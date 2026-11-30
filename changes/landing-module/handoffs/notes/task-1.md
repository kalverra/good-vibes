# Task 1 handoff

## Done

- Added `internal/ship/screen.go` with `Action`, `File`, `Problem`, `Preflight`, `ScreenOptions`, `PRResult`, and
  `ScreenResult`, plus the action constants (`Merge`, `Switch`, `Keep`, `Overwrite`, `Stash`, `Recheck`, `Sign`,
  `OpenPR`).
- `tui.Land` now takes `ship.ScreenOptions` and returns `ship.ScreenResult`. The screen keeps only the unexported
  `landBack` action for its signing view.
- `App.Land`, `internal/cli/land.go`, and the tui and cli tests now use the ship types.
- Added `internal/ship` to the `covers` list in `docs/concepts/orchestrated-runs.md`.
- Gate fix: removed the unreachable nil check in `internal/orchestrate/turn.go` because `stopBlocked` always returns an
  error, dropped the constant question argument from the `writeBlockRequest` test helper, and let `rumdl` reflow
  `docs/decisions/role-turn.md`.

## Deviations

None.

## Open issues

- The recovery rules (`blocked`, `switchBlockers`, `preflightView`, `problemFromPreflight`) still live in cli and tui.
  Phase 2 moves them into ship.
- The ship package holds the model only. Its ports, entry points, and fake-backed tests arrive in the next phase.

## Next-phase notes

- The action constants are `ship.Merge`, `ship.Switch`, `ship.Keep`, `ship.Overwrite`, `ship.Stash`, `ship.Recheck`,
  `ship.Sign`, and `ship.OpenPR`. The design's prose already uses those short names.
- `tui` imports `ship`; `ship` imports only `io` today, so the planned dependency direction holds.

## Commit

Move the landing screen model into ship

The screen model is the seam between the terminal view and the landing
rules, so it needs a home both tui and cli can import without pulling
the landing flow into a command package. The gate also needed the
blocked-turn error path simplified so staticcheck stops seeing a nil
check that can never fail.
