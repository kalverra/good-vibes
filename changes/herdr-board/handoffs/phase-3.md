# Phase 3 handoff

## Done

- `boards.js` opens a running run's board from the panel. `syncBoards(feed)` runs beside `syncSpaces` on every panel
  render. For a run whose status is `running`, whose run has a terminal, and whose id is not already in the
  `good-vibes.boards` shared record, it:
  - finds the pane that owns the run's terminal;
  - records the run's project, that tab, and the good-vibes mod panes already in the tab, then splits the terminal's
    pane to the right with `{ board: { project, slug, run } }`;
  - zooms the new pane once on a later render, when the good-vibes mod pane that was not there before appears;
  - falls back to a `gv <slug> board` tab when the terminal has no pane, such as one a layout block shows.
- The record keeps a closed board closed for that run. It is pruned for runs that left a project the feed successfully
  read, so it does not grow without bound.
- `main.js` calls `syncBoards` from the panel render only, next to `syncSpaces`.
- `implement`'s plain output line is now `Run board and details are in the good-vibes panel.`
- `boards.js` is part of the embedded mod and the install tests list it beside `board.js` and expect ten files.
- Docs: `docs/guides/herdr.md` has a new **The run board** section covering auto-open, the phase pipeline, the Now
  Running stage, the phase task checklist, the controls, the panel-must-load limit, and the fallback tab. The panel
  actions and plain output sections now mention the board and the new line. `docs/concepts/orchestrated-runs.md` carries
  the same plain output line.
- Checks: `go test ./...`, `golangci-lint run ./...`, and `good-vibes docs lint` all pass.

## Deviations

- The shared record stores each run's project as well as its tab and existing mod panes. Pruning needs to know which
  project the feed actually read; a failed read leaves that project's records alone instead of treating its absence as a
  run that left.
- The record is written before `pane.split` or `tab.new`, matching `syncSpaces`, so a second copy of the panel sees the
  run as taken and does not open a duplicate board. The cost is that a split the app rejects still leaves a record, so
  auto-open does not retry that run; the panel's **Board** button still opens it.
- The design said the new pane is zoomed on a later render. The implementation zooms on the next `syncBoards` render that
  can see the new good-vibes mod pane in the recorded tab, which is the same idea but makes the trigger explicit.

## Open issues

- The board has still not been exercised in the running app here. The split, one-time zoom, tab fallback, closed-board
  memory, and space switching all need the manual pass in Verification.
- The zoom depends on a later panel render after the split. If the panel never renders again, the board stays a split
  rather than filling the tab. **Log** still switches between the board and terminal, and the run is unaffected.
- Auto-open only sees the project the panel is currently following. A run that starts in another project gets no board
  until that project is shown in the panel.
- The panel's **Board** button opens a fresh split through `openBoard` and does not update the shared record. A board
  reopened that way is not zoomed, and closing it does not change what auto-open remembers.
- `tsc -p internal/herdr/mod` still cannot run as written in this worktree: the folder has `jsconfig.json`, not
  `tsconfig.json`, and the installed app's type files are not resolvable from the repo. The Go checks and `docs lint`
  are green.

## Next-phase notes

- Phase 3 is the last design phase, so the next step is the closeout. It should record the manual app pass as the one
  remaining verification gap and note that auto-open lives in the mod, not the binary.
- Anyone changing auto-open should keep the record-before-split order, key by run id rather than terminal (a terminal can
  change), and keep the prune limited to projects whose feed read succeeded. Reuse the `{ board: { project, slug, run } }`
  props shape that `openBoard` already writes.
- Auto-open deliberately ignores stopped, blocked, and finished runs. A board for those opens only from the panel's
  **Board** button, and a closed board stays closed for its run.
- After an app or binary upgrade, `good-vibes herdr setup` must run to install `boards.js`; an older installed mod has no
  auto-open.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `internal/cli/herdr_test.go`
- `internal/cli/implement.go`
- `internal/herdr/install_internal_test.go`
- `internal/herdr/install_test.go`
- `internal/herdr/mod/boards.js`
- `internal/herdr/mod/main.js`

## Run log

- Mode: 
- Checkpoints: task-6, task-7
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
