# Phase 1: Phase 1: Move the screen model and recovery rules into ship

## Done

### Task 1: Add `internal/ship` with the screen model moved from `internal/tui/land.go` (`Action`, `File`, `Problem`, `Preflight`, `ScreenOptions`, `PRResult`, `ScreenResult`); `tui.Land` takes and returns them, and `App.Land`, `land.go`, and the tui and cli tests use them. Add `internal/ship` to `orchestrated-runs` `covers`.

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

### Task 2: Move `blocked`, `switchBlockers`, `preflightView`, the conflict problem, `dirtyTreeError`, and `mergeConflictError` into ship as pure functions with table tests over literal `gitx.LandPreflight` values; the cli session calls them.

- Added `internal/ship/recovery.go` with pure functions over `gitx.LandPreflight`: `Blocked`, `SwitchBlockers`,
  `PreflightView`, `ConflictProblem`, and `DirtyTreeError`, plus the exported `MergeConflictError` and a `Decisions`
  value for the recovery choices made so far.
- The cli session now calls those functions. It keeps the git inspection and `preflightFor` calls, but no longer owns
  the recovery rules, and `mergeConflictError`/`dirtyTreeError`/`conflictFiles` are gone from `internal/cli/land.go`.
- Added `internal/ship/recovery_test.go` with table tests built from literal `gitx.LandPreflight` values for each
  function, covering every `CanOverwrite`, `CanStash`, and switch-blocker case.

## Deviations

None.

## Open issues

### Task 1

- The recovery rules (`blocked`, `switchBlockers`, `preflightView`, `problemFromPreflight`) still live in cli and tui.
  Phase 2 moves them into ship.
- The ship package holds the model only. Its ports, entry points, and fake-backed tests arrive in the next phase.

### Task 2

- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight` after a
  recheck. It repeats the reason strings in `ship.Blocked`, but it works on the screen view rather than a
  `gitx.LandPreflight`, so it was left for a later phase.
- `MergeConflictError` now has exported fields. The cli builds it in `applyLandMode` and matches it with
  `errors.AsType`; keep the fields in sync with the conflict problem if the error gains detail.

## Next-phase notes

### Task 1

- The action constants are `ship.Merge`, `ship.Switch`, `ship.Keep`, `ship.Overwrite`, `ship.Stash`, `ship.Recheck`,
  `ship.Sign`, and `ship.OpenPR`. The design's prose already uses those short names.
- `tui` imports `ship`; `ship` imports only `io` today, so the planned dependency direction holds.

### Task 2

- Recovery entry points are `ship.Blocked(preflight, decisions, runID)`, `ship.SwitchBlockers(merge, checkout)`,
  `ship.PreflightView(preflight, runID)`, `ship.ConflictProblem(conflict, preflight, runID)`, and
  `ship.DirtyTreeError(branch, preflight)`.
- `ship.Decisions` holds `Action`, `OverwriteStale`, and `StashConflicts`. The session still keeps its own fields; a
  later phase can fold them into this value when it groups the session state.
- `internal/ship` now imports `gitx` in addition to `io`, so the planned dependency direction still holds.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/role-turn.md`
- `internal/cli/cli.go`
- `internal/cli/cli_test.go`
- `internal/cli/export_test.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/orchestrate/turn.go`
- `internal/orchestrate/turn_internal_test.go`
- `internal/ship/recovery.go`
- `internal/ship/recovery_test.go`
- `internal/ship/screen.go`
- `internal/tui/land.go`
- `internal/tui/land_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.2s, test 1m14.2s, tidy 0s; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
