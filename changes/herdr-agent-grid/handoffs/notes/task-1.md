# Task 1

## Done

- Completed the Verification step 1 hand check against `hc 0.1.21` and `herdr-app 0.1.15` and recorded the results in `internal/runner/wall.go` and `changes/herdr-agent-grid/design.md`.
- Replaced the watch pane in `internal/runner/wall.go` with `Wall{Space, Tab, Slots}` and `Slot{Role, Pane, Terminal}`, `shape(n)` capped at two columns, `pane.split` grid construction, `hc label` placeholder tagging (`gv.run`, `gv.role=slot`, `gv.change`), resume reuse/rebuild, and an `appClient` wrapping `herdr-app` with an injectable `AppCommand`.
- Updated `internal/runner/wall_test.go` and `internal/runner/core_test.go` for the new `Wall` shape, `shape(n)` (0–7), grid construction, resume reuse/rebuild, and `appClient.showTerminal`.
- Removed `Watch`, `wallWatchArgv`, `Options.WatchCommand`, and `watchCommand` across `internal/runner/wall.go`, `internal/orchestrate/run.go`, `internal/orchestrate/wall.go`, and `internal/cli/implement.go`.
- Dropped `feed.Wall.terminal`, bumped `feed.Version` and `FEED_VERSION` in `internal/herdr/mod/feed.js` to `7`, and updated `internal/feed/testdata/document.golden.json` and the fixture run state.

## Deviations

- Hand check showed three same-direction splits halve (`1/2, 1/4, 1/4`: 204, 100, 100 cols), so `shape(n)` caps each row at 2 columns (`5 -> [2,2,1]`, `6 -> [2,2,2]`) as noted in `design.md` Risks instead of 3-column rows.
- Hand check showed `pane.split` returns `{"pane", "terminal"}` directly, so `herdr-app ls` is only needed to read back slot 0's pane id after `hc run`.

## Open issues

- Hand check showed `herdr-app do terminal.show` steals focus to the target space, tab, and pane (even though `hc run` and `pane.split` do not). Task 2's `Grid.Show` should account for or document this focus behavior.

## Next-phase notes

- `appClient.showTerminal(ctx, terminal, pane)` is already implemented and tested in `internal/runner/wall.go` for `Grid.Show` to call in Task 2.
- `WallOptions.Slots` defaults to `4` when `<= 0` and caps at `6`; `ensureWall` in `internal/orchestrate/wall.go` should pass the roster-derived slot count once `Grid` is wired up.
