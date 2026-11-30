# Task 2 handoff

## Done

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

- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight` after a
  recheck. It repeats the reason strings in `ship.Blocked`, but it works on the screen view rather than a
  `gitx.LandPreflight`, so it was left for a later phase.
- `MergeConflictError` now has exported fields. The cli builds it in `applyLandMode` and matches it with
  `errors.AsType`; keep the fields in sync with the conflict problem if the error gains detail.

## Next-phase notes

- Recovery entry points are `ship.Blocked(preflight, decisions, runID)`, `ship.SwitchBlockers(merge, checkout)`,
  `ship.PreflightView(preflight, runID)`, `ship.ConflictProblem(conflict, preflight, runID)`, and
  `ship.DirtyTreeError(branch, preflight)`.
- `ship.Decisions` holds `Action`, `OverwriteStale`, and `StashConflicts`. The session still keeps its own fields; a
  later phase can fold them into this value when it groups the session state.
- `internal/ship` now imports `gitx` in addition to `io`, so the planned dependency direction still holds.

## Commit

Move the landing recovery rules into ship

The recovery rules decide what blocks a landing and which fixes to offer, so they belong with the screen model rather
than in a command package. Moving them makes the rules testable from literal preflights and keeps cli to wiring and
terminal output.
