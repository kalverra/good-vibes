# Phase 1: Phase 1: Agents show in a fixed grid, without the watch pane

## Done

### Task 1: Build the grid and its record: replace the watch pane with slots in `OpenWall`, with `shape(n)`, `pane.split` construction, labeled placeholders, reuse and rebuild on resume, and a `herdr-app do` client with an injectable command. Do the hand check from Verification step 1 first and write its results into the file's header comment. Change `Wall` to `{Space, Tab, Slots}`, drop `feed.Wall.terminal`, bump the feed version to 7 in Go and in the mod, and update the golden file. Remove `Watch`, `wallWatchArgv`, `Options.WatchCommand`, and `watchCommand`.

- Completed the Verification step 1 hand check against `hc 0.1.21` and `herdr-app 0.1.15` and recorded the results in `internal/runner/wall.go` and `changes/herdr-agent-grid/design.md`.
- Replaced the watch pane in `internal/runner/wall.go` with `Wall{Space, Tab, Slots}` and `Slot{Role, Pane, Terminal}`, `shape(n)` capped at two columns, `pane.split` grid construction, `hc label` placeholder tagging (`gv.run`, `gv.role=slot`, `gv.change`), resume reuse/rebuild, and an `appClient` wrapping `herdr-app` with an injectable `AppCommand`.
- Updated `internal/runner/wall_test.go` and `internal/runner/core_test.go` for the new `Wall` shape, `shape(n)` (0–7), grid construction, resume reuse/rebuild, and `appClient.showTerminal`.
- Removed `Watch`, `wallWatchArgv`, `Options.WatchCommand`, and `watchCommand` across `internal/runner/wall.go`, `internal/orchestrate/run.go`, `internal/orchestrate/wall.go`, and `internal/cli/implement.go`.
- Dropped `feed.Wall.terminal`, bumped `feed.Version` and `FEED_VERSION` in `internal/herdr/mod/feed.js` to `7`, and updated `internal/feed/testdata/document.golden.json` and the fixture run state.

### Task 2: Show agents in their slots: add `Grid.Show` with the claim and memo, give `coreHost` the `place` hook, and start agents without `herdr.*` labels. Place fresh agents, adopted spares, and kept agents on resume. Keep warm spares unplaced until adoption. Create one `Grid` in `ensureWall`, size it from the roster, and pass it to every lane runner. Tests cover replacement in the same slot, a spare adopted into the role's slot, parallel lanes, and a lane race under `-race`.

- Added `Grid` and `Grid.Show` in `internal/runner/grid.go` with mutex-guarded slot claiming, `role -> terminal` memoization, `save` persistence on new claims, and `pane.split` down growth when all slots are taken.
- Added the `placeHost` interface and `roleAdapter.place` in `internal/runner/runner.go`, replaced `Options.Wall` with `Options.Grid`, and placed kept live agents on resume and newly adopted warm spares.
- Updated `coreHost` in `internal/runner/core.go` to implement `place`, drop `herdr.*` labels from `hc run`, place non-warm fresh agents immediately after `hc run` (before `awaitReady`), and leave warm spares unplaced until adoption.
- Updated `internal/orchestrate/wall.go`, `internal/orchestrate/run.go`, and `internal/orchestrate/lane.go` so `ensureWall` sizes the grid from the roster and active parallel lanes (`wallSlotCount`), builds one shared `Grid`, and passes it to every lane runner.
- Updated `internal/runner/core_test.go` and added `internal/runner/grid_test.go` and `internal/orchestrate/wall_test.go` covering slot claiming/memoization, replacement in the same slot, warm spare adoption, kept agents on resume, parallel lanes, a `-race` concurrency test on `Grid.Show`, and roster-based slot sizing.

## Deviations

### Task 1

- Hand check showed three same-direction splits halve (`1/2, 1/4, 1/4`: 204, 100, 100 cols), so `shape(n)` caps each row at 2 columns (`5 -> [2,2,1]`, `6 -> [2,2,2]`) as noted in `design.md` Risks instead of 3-column rows.
- Hand check showed `pane.split` returns `{"pane", "terminal"}` directly, so `herdr-app ls` is only needed to read back slot 0's pane id after `hc run`.

### Task 2

- `placeHost.place(ctx, terminal, role)` takes the terminal address (`terminal.Address` / `agentInfo.Pane`) rather than the agent name, avoiding an extra `hc get` when `startWith` and `ensure` already have the terminal address.

## Open issues

### Task 1

- Hand check showed `herdr-app do terminal.show` steals focus to the target space, tab, and pane (even though `hc run` and `pane.split` do not). Task 2's `Grid.Show` should account for or document this focus behavior.

### Task 2

- `Grid.Show` does not yet recover from a closed slot pane (`terminal.show` returning pane gone) or release finished lanes and dropped roles (`Grid.Release` / `Runner.Retire`); those belong to the next task.

## Next-phase notes

### Task 1

- `appClient.showTerminal(ctx, terminal, pane)` is already implemented and tested in `internal/runner/wall.go` for `Grid.Show` to call in Task 2.
- `WallOptions.Slots` defaults to `4` when `<= 0` and caps at `6`; `ensureWall` in `internal/orchestrate/wall.go` should pass the roster-derived slot count once `Grid` is wired up.

### Task 2

- `Grid` in `internal/runner/grid.go` owns `mu`, `wall`, `shown`, `app`, `hc`, `opts`, and `save`, so Task 3 can add `Grid.Release` and closed-pane rebuilds directly on `Grid`.

## Files touched

- `internal/cli/implement.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/herdr/mod/feed.js`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/wall.go`
- `internal/orchestrate/wall_test.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/grid.go`
- `internal/runner/grid_test.go`
- `internal/runner/runner.go`
- `internal/runner/wall.go`
- `internal/runner/wall_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 16.3s, test 1m24.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
