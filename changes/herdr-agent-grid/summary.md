---
slug: herdr-agent-grid
run: 20261113-145219-herdr-agent-grid
outcome: done
generated: 2026-11-13T15:47:02Z
---

# Run summary: herdr-agent-grid

## Outcome

- Status: done
- Branch: herdr-agent-grid
- Final verdict: agy@gemini-4-hydrogen-high approved (issues: 0)

## Totals

- Tasks: 6 of 6
- Phases: 3
- Checkpoints: 7
- Duration: 45m30s
- Cost: $—
- Fresh input tokens: 210920
- Cache read tokens: 1790778
- Cache write tokens: 0
- Output tokens: 27776

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 2029474 | $— |

## Phases

### Phase 1: Agents show in a fixed grid, without the watch pane

Tasks:

- [x] Build the grid and its record: replace the watch pane with slots in `OpenWall`, with `shape(n)`, `pane.split` construction, labeled placeholders, reuse and rebuild on resume, and a `herdr-app do` client with an injectable command. Do the hand check from Verification step 1 first and write its results into the file's header comment. Change `Wall` to `{Space, Tab, Slots}`, drop `feed.Wall.terminal`, bump the feed version to 7 in Go and in the mod, and update the golden file. Remove `Watch`, `wallWatchArgv`, `Options.WatchCommand`, and `watchCommand`.
- [x] Show agents in their slots: add `Grid.Show` with the claim and memo, give `coreHost` the `place` hook, and start agents without `herdr.*` labels. Place fresh agents, adopted spares, and kept agents on resume. Keep warm spares unplaced until adoption. Create one `Grid` in `ensureWall`, size it from the roster, and pass it to every lane runner. Tests cover replacement in the same slot, a spare adopted into the role's slot, parallel lanes, and a lane race under `-race`.

Phase totals: 2 checkpoints, 17m59s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Recover and clean up

Tasks:

- [x] Recover from a closed pane or tab: rebuild a lost slot on the next `Show`, warn once and fall back to sub-agents when no slot is live or `herdr-app` is missing, and never stop the run. Tests cover both paths.
- [x] Release slots: add `Runner.Retire` and `Grid.Release`. Retire a lane's roles when it finishes and the roles a new lineup drops, and never on a stop path. A new role takes the lowest free slot. Tests cover a shrinking lineup, a finished parallel lane, slot reuse, and a stop that keeps every pane.
- [x] Remove the panel pointer: delete `writePanelPointer`, `showsPanelPointer`, and their tests, so the dashboard runs in the app without a pointer line. Add a test that `auto` resolves to the dashboard in the app and `--ui plain` still resolves to plain.

Phase totals: 3 checkpoints, 21m15s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Docs

Tasks:

- [x] Docs: rewrite the wall paragraphs and the "Layout and logs" section of `docs/guides/herdr.md`, and fix its statements that the app uses plain output and that the watch pane draws the run. Update the runners section of `docs/concepts/orchestrated-runs.md`, the `wall` shape and the `watch` text in `docs/reference/commands.md`, and the plain-output sentence in `docs/reference/config.md`. Refresh `sources` and `last_verified` front matter, then run `good-vibes docs lint` and `good-vibes docs index`.

Phase totals: 2 checkpoints, 6m15s, $—, 2001698 input / 27776 output / 1790778 cache read / 0 cache write tokens

Checkpoints: task-6, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Docs: rewrite the wall paragraphs and the "Layout and logs" section of `docs/guides/herdr.md`, and fix its statements that the app uses plain output and that the watch pane draws the run. Update the runners section of `docs/concepts/orchestrated-runs.md`, the `wall` shape and the `watch` text in `docs/reference/commands.md`, and the plain-output sentence in `docs/reference/config.md`. Refresh `sources` and `last_verified` front matter, then run `good-vibes docs lint` and `good-vibes docs index`.

- Rewrote the wall paragraphs, warm-spare pane note, agent-finding text, worktree-spaces references, and "Layout and logs" section in `docs/guides/herdr.md` to describe the steady slot grid, placeholder terminals, slot release/reuse, and default dashboard output in the desktop app.
- Updated the `Runners` section of `docs/concepts/orchestrated-runs.md` to remove the stale plain-output and pointer-line statements and document the wall slot grid.
- Updated `docs/reference/commands.md` (`version: 7`, `wall` shape without `terminal`, `watch` text without the watch-pane reference, and `internal/feed/*.go` in `sources`).
- Removed the stale plain-output sentence from `docs/reference/config.md`.
- Ran `good-vibes docs lint` and `good-vibes docs index` (`docs/llms.txt` updated).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
