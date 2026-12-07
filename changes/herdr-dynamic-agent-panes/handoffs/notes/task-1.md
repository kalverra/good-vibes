# Task 1: Record the run pane instead of pre-opening wall slots

## Done

- `Wall` now records `RunPane`; `Slots` describes only the ephemeral panes that are currently open.
- `OpenWall` locates the run terminal's pane and returns `{Space, Tab, RunTab: true, RunPane}` without opening any placeholder panes.
- A prior wall's leftover `gv.run` + `gv.role=slot` placeholders are killed and removed best-effort before the new wall is recorded.
- Removed the static start/resume/reuse/repair code, the unused `WallOptions.Slots` field, and `wallSlotCount` from `internal/orchestrate/wall.go`; `ensureWall` no longer sizes the grid.
- Tests cover zero-pane startup, stale cleanup with live and finished placeholders, cleanup failure tolerance, and the new `run_pane` record field.

## Deviations

- The design lists removing `shape`, `runTabShape`, `wallShape`, `splitNeighbor`, and `liveNeighbor` with the static repair code. `Grid` still uses those helpers until Phase 1 Task 2 rewrites it, so this task removed only the now-unused repair/start/resume code and left the helpers for Task 2. Removing them now would not compile.

## Open issues

- `Grid.Show` still returns early when `Wall.Slots` is empty. Between this task and Task 2 no agent pane opens, which is expected for the intermediate phase; Task 2 must replace that path with dynamic split/show.
- Stale cleanup lists with `hc ls --all`, so finished placeholders are removed too, while only live ones are killed. `hc rm` immediately after `hc kill` remains best-effort as before.

## Next-phase notes

- `Grid.Show` should anchor the first split on `Wall.RunPane` with direction `"right"`, stack later concurrent agents `"down"`, and persist the opened slot through `save`.
- `maxWallSlots` was removed with the startup sizing code; Task 2 should reintroduce the cap of 6 where `Show` opens panes.
- Nothing else reads `Wall.Slots` at startup anymore, so the grid is free to treat it as the live pane table.

## Commit

Record run pane instead of pre-opening wall slots

Opening placeholder panes before any agent runs wastes the run tab and forces static slot repair logic. Recording the run pane and opening panes only when agents activate is the first step toward that lifecycle.
