# Phase 1 handoff: Open the run wall and place agents in it

## Done

- Spiked the Herdr facts by hand on 2026-11-11 against `hc` 0.1.20 and `herdr-app` 0.1.15, and recorded them in the
  header of `internal/runner/wall.go`. A labeled child of the run terminal gets a pane. Herdr keeps unknown ids as
  given. The first child opens an unnamed space at its folder; later children append as panes on the right at equal
  width. Adoption does not take focus. Labeled children still end with the run terminal. Kill then rm closes a kept
  terminal's pane at once and removes the record; keep only replaces a terminal lost to a core crash. Picked the
  worktree-space branch, with no fallback needed.
- Added `runner.Wall`, `runner.WallOptions`, and `runner.OpenWall`. It proposes deterministic ids (`gv-<12 hex>`, tab
  `-<12 hex>-w`), starts the watch pane with `hc run --bg --json --no-notify` and the `herdr.*`/`gv.*` labels, reads
  the adopted ids back with `hc get` for up to 5 seconds, and reuses a saved wall whose terminal is live and carries the
  run's `gv.run`. A dead, missing, finished, or other-run terminal starts a new wall.
- Added `Run.Wall` to the run record, `orchestrate.Options.WatchCommand`, and `implement`'s `watchCommand()` from
  `os.Executable()`. `runner.ensureWall` runs once per process during `setup`, before adapters resolve. It only acts
  for the Herdr runner in the desktop app with a watch command, takes the lock to save, warns once on failure, and
  leaves the wall empty so agents start as today's sub-agents.
- Added `runner.Options.Wall` and the `herdr.space`/`herdr.tab` labels in `coreHost.start`. `resolveRoles` passes
  `r.wall()` for every lane, so all lanes of a parallel run share one wall and a replacement agent rejoins the tab.
- Added `watch --hold`: the loop keeps drawing after the run is done, renders a failed load as one line through
  `watch.RenderError` and retries on the next tick, and uses the terminal width when `--width` is unset. A still watcher
  still prints one frame and returns, with or without hold.
- Tests use a fake hc for wall start, adopted-id read-back, live reuse, dead/missing/other-run previous walls, start
  failure, missing labels, and no-wall cases. Core tests cover per-lane agent args and replacement. Watch tests cover
  hold, stop at done, retry after a failed load, the still-watcher error path, and one-line error rendering.
- Updated `docs/guides/herdr.md` (Run agents, Find the agents, Layout and logs, Worktree spaces) and the `watch` entry
  in `docs/reference/commands.md`.

## Deviations

- **Watch width applies beyond held watches.** The design said a held watch without `--width` uses the terminal width.
  The loop now does that for every animated watcher (and for `--once` on a terminal); a non-terminal still gets 100.
  `--width 0` means auto, so the old "at least 20" check now skips zero.
- **`internal/herdr/install.go` `checkTimeout` rose from 30s to 90s.** Not in the design. `herdr-app check` can take
  over a minute on a loaded machine, and the 30s bound was failing installs during verification. No mod behavior
  changed.
- **Failed-load rendering lives beside the renderer.** The design implied a one-line error without naming a function;
  it is `watch.RenderError` so the loop and its tests share one formatter.
- **Worktree spaces docs describe both spaces.** The panel still opens its own `gv <slug>` space until Phase 3, so the
  guide says the wall is beside that space instead of claiming the panel already follows the wall. Phase 3 replaces the
  paragraph.
- **`Run.Wall` imports `internal/runner` from `internal/orchestrate/state.go`.** The design wrote the field's type
  without a package; the concrete type is `*herdrrunner.Wall` so the record and the wall types cannot drift. There is no
  import cycle.

## Open issues

- Until Phase 3, a run in the app has two spaces at the worktree: the wall (panes) and the panel's `gv <slug>` (blank
  shell, then diff view). That is expected, but it is the most visible seam for anyone testing this phase.
- The watch pane shows the run view only. Check rows and failure tails are Phase 2 work; `--hold` freezes whatever the
  pane last rendered, so a held pane from an earlier binary shows the old format until the tab is reopened.
- The wall read-back waits 5 seconds for `herdr.*` labels. If the app is slow enough to miss that, `ensureWall` warns and
  the process keeps sub-agent placement; `wallTried` prevents a retry in that process. A resume in a new process tries
  again.
- The wall's labels are deterministic per run id. If a previous watch pane died while another pane kept the tab alive, a
  resumed run's new watch pane joins that same tab instead of opening a second one.
- The watch pane carries `gv.role=wall`, so `hc ls` lists it beside the agents. The panel's role pills come from the run
  record, so they do not show it.

## Next-phase notes

- Read `Run.Wall` through `r.wall()`, which holds the lock; do not read `r.run.Wall` directly from a lane. `ensureWall`
  saves it before any adapter resolves, so `resolveRoles` can pass it on the first task.
- Any new `hc run` for this run's agents should keep using `runner.Options.Wall`. Do not open a second wall or start a
  second watch pane per lane.
- Phase 2's check rows render in the wall pane, so keep the line compact and read the width from `--width`/the terminal.
  `watch.RenderError` is only for a failed load; check failures belong in the run view, not the error line.
- Phase 3 must stop `syncSpaces` from running `space.new` for a running run and claim `run.wall.space` instead. Also
  remove the "panel opens its own space" sentence this phase left in `docs/guides/herdr.md`.
- Phase 4's `programs.json` and icon work is independent of the wall; the watch pane runs the good-vibes binary, so the
  shaka will cover it once the icon entry exists.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `go.mod`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/watch.go`
- `internal/cli/watch_internal_test.go`
- `internal/herdr/install.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/wall.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/runner.go`
- `internal/runner/wall.go`
- `internal/runner/wall_test.go`
- `internal/watch/render.go`
- `internal/watch/render_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 1
