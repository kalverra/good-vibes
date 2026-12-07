# Phase 1: Phase 1: Zero-slot `OpenWall` and dynamic `Grid` open/close

## Done

### Task 1: Update `Wall` (`RunPane`) and `OpenWall` in `internal/runner/wall.go` to locate the run…

- `Wall` now records `RunPane`; `Slots` describes only the ephemeral panes that are currently open.
- `OpenWall` locates the run terminal's pane and returns `{Space, Tab, RunTab: true, RunPane}` without opening any placeholder panes.
- A prior wall's leftover `gv.run` + `gv.role=slot` placeholders are killed and removed best-effort before the new wall is recorded.
- Removed the static start/resume/reuse/repair code, the unused `WallOptions.Slots` field, and `wallSlotCount` from `internal/orchestrate/wall.go`; `ensureWall` no longer sizes the grid.
- Tests cover zero-pane startup, stale cleanup with live and finished placeholders, cleanup failure tolerance, and the new `run_pane` record field.

### Task 2: Update `Grid` in `internal/runner/grid.go` so `Show` dynamically splits `RunPane` right…

- `Grid.Show` now opens a pane on first activation, splitting `Wall.RunPane` `"right"` and stacking concurrent agents `"down"` from the last open pane.
- `Show` reuses a role's open pane for a warm-spare or replacement terminal, snapshots focus before `terminal.show`, restores it after, and memoizes each visible terminal.
- A first split retries once after re-locating the run pane when the saved `RunPane` is stale; `maxWallSlots` caps concurrent visible agents at 6.
- Added `Grid.Hide` and `Grid.Close`: they detach with `terminal.show {pane}`, kill only the ephemeral `gv.role=slot` placeholder, drop the slot, and persist the wall.
- `Release` now closes the role's pane, and the unused static shape/repair helpers and their tests are gone.

## Deviations

### Task 1

- The design lists removing `shape`, `runTabShape`, `wallShape`, `splitNeighbor`, and `liveNeighbor` with the static repair code. `Grid` still uses those helpers until Phase 1 Task 2 rewrites it, so this task removed only the now-unused repair/start/resume code and left the helpers for Task 2. Removing them now would not compile.

### Task 2

- The design says the first split retries after re-locating a stale `RunPane`. The grid resolves the run terminal from `WallOptions.Terminal` or `HC_TERMINAL_ID` in `Environ`, since `ensureWall` does not pass a terminal into `NewGrid`.
- `Grid.Show` errors no longer disable the grid unless `herdr-app` is missing. A failed split or show cleans up any new placeholder and warns through the existing caller, leaving later activations free to retry.

## Open issues

### Task 1

- `Grid.Show` still returns early when `Wall.Slots` is empty. Between this task and Task 2 no agent pane opens, which is expected for the intermediate phase; Task 2 must replace that path with dynamic split/show.
- Stale cleanup lists with `hc ls --all`, so finished placeholders are removed too, while only live ones are killed. `hc rm` immediately after `hc kill` remains best-effort as before.

### Task 2

- Nothing calls `Grid.Hide` or `Grid.Close` from the turn lifecycle yet, so panes stay open after a turn until Phase 2 wires `coreHost.hide`, `roleAdapter.finish`/`Answered`, and the clean-finish path. `Release` does close a retired role's pane.
- `internal/orchestrate/retire_internal_test.go` now models dynamic panes: retiring a role closes its pane and a later activation opens a fresh pane instead of reusing a static empty slot.
- `docs/guides/herdr.md` still describes the placeholder-slot wall; Task 3 updates it.

## Next-phase notes

### Task 1

- `Grid.Show` should anchor the first split on `Wall.RunPane` with direction `"right"`, stack later concurrent agents `"down"`, and persist the opened slot through `save`.
- `maxWallSlots` was removed with the startup sizing code; Task 2 should reintroduce the cap of 6 where `Show` opens panes.
- Nothing else reads `Wall.Slots` at startup anymore, so the grid is free to treat it as the live pane table.

### Task 2

- Wire `coreHost.hide` to `Grid.Hide`, call it from `roleAdapter.finish` and `Answered` when the turn settles without `statusBlocked`, and call `Grid.Close` on a clean run finish.
- Keep the `shown` memo in sync on swaps: `Slot.Terminal` is the placeholder address, while `shown[role]` is the live agent currently displayed in that pane.
- A blocked turn should leave its pane open; do not hide on `statusBlocked`, and hide once `Answered` settles cleanly.

## Files touched

- `docs/decisions/tui/implement-dashboard-redesign.md`
- `docs/decisions/tui/launchpad-start-screen-redesign.md`
- `docs/reference/run-state.md`
- `internal/orchestrate/retire_internal_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/wall.go`
- `internal/orchestrate/wall_test.go`
- `internal/runner/core_test.go`
- `internal/runner/grid.go`
- `internal/runner/grid_test.go`
- `internal/runner/wall.go`
- `internal/runner/wall_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 5.7s, test 26s, test-runs 2m31.8s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 3; verify failures: 0
