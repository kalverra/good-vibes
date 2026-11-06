# Phase 2 handoff

## Done

- `Feed` takes an optional pinned project, so a board reads its run's project whatever space is active. `main.js` routes
  `props.board = { project, slug, run }` to the new `Board` view, and still routes `{ file }` to the document viewer and
  no props to the panel.
- `board.js` draws four sections from the version 4 feed:
  - a header with the change title, slug, run status, phase position, active time, tokens, spend, and the **Log**,
    **Resume**, and **Worktree** controls;
  - a phase pipeline strip with folded done and queued segments, one pill per active phase, and a final gate pill.
    Clicking a segment cycles through its phases and clicking an active phase selects it;
  - a Now Running stage with one spotlight card per active task or phase activity, side by side for parallel lanes,
    plus a final gate card and a compact idle bar when nothing is in flight. Cards carry a working/review badge, round,
    verify status, lane or phase label, text, usage, a **Peek** control, and a blocked `needs you` control;
  - the selected phase's heading and task checklist in design order, with state markers, lane/round/blocked badges, and
    per-task usage.
- The selected phase follows the first active phase when nothing is clicked, and the last phase for a finished run. A
  newer run for the same change shows a banner that reopens the board for the newest run.
- The panel's change card now has a **Board** button that opens the board in a split to the right.
- `board.js` is part of the embedded mod, and the install tests list it and count nine files.
- Fixed a data race the new step saving exposed. Parallel reviewers share one lane cursor and write usage while another
  reviewer saves, so a reviewer batch now saves its shared step once before its goroutines start. `callHarness` skips
  the step save for reviewer turns, and every step write goes through `lane.setStep`, which holds the run lock that
  `save` holds while it encodes the state.

## Deviations

- The design said `callHarness` saves the step before every turn. That is true for worker, verify, and final turns, but
  not for a parallel reviewer batch: saving from each reviewer raced with the other reviewers' usage writes. The batch
  saves the shared step once, before starting its reviewers.
- Step writes hold the run lock. A group lane's step is part of the run record another lane marshals, so an unguarded
  write raced with `saveLane`.
- A folded segment click cycles through its phases one at a time. The design allowed expanding or cycling, and cycling
  keeps the checklist to one phase at a time.
- The Log control's no-pane fallback uses `pane.focus {terminal}`, the app's documented way to focus a terminal that a
  layout block shows without a pane. The design only said "focuses the terminal".
- The board's stage agent lookup matches `terminals()` labels (`gv.run`, `gv.team`, `gv.role`) the way `panel.js` does,
  rather than looking through `agents()` first.

## Open issues

- `tsc -p internal/herdr/mod` cannot run as written in this worktree: the folder has `jsconfig.json`, not
  `tsconfig.json`, and the app-generated `herdr.d.ts` is not present or resolvable from the repo. The binary checks
  (`golangci-lint`, `go test`, `docs lint`) are green, and `go test -race ./internal/orchestrate/` is green. A reviewer
  who wants the TypeScript check can run it inside an installed mod, where the app writes the type files.
- The board has not been exercised in the running app here. The layout follows the existing panel and document views,
  but the split, zoom, peek, and focus controls still need the manual pass in Verification.
- The `integrate` activity is still attached to the phase named by the run cursor. The board labels that stage "Parallel
  group", but the checklist selection can still point at that phase while the group lands.
- If the app does not populate `gv.team` or `gv.role` on an agent terminal, a stage card falls back to the first live
  terminal for the run and shows no Peek button. The blocked `needs you` pill still shows without an agent.

## Next-phase notes

- Phase 3 adds `boards.js`. Reuse the props shape that `openBoard` writes: `{ board: { project, slug, run } }` with
  `run.project` (the project root), the change slug, and the exact run id.
- `openBoard` already splits to the right for the panel's **Board** button. Auto-open needs the extra steps from the
  design: find the run terminal's pane, remember the tab's existing mod panes, split, then zoom the new pane once.
- Do not add per-reviewer step saves back. Use `saveStep` for sequential turns and `setStep` for clears or writes that
  another lane's save can see.
- A finished or never-started run shows the compact idle stage, so phase 3's auto-open should copy `syncSpaces`: open
  only when the feed says the run is running and has a terminal.
- The board owns no state beyond the selected phase; a later refresh replaces the whole view from the feed.

## Files touched

- `internal/herdr/install_internal_test.go`
- `internal/herdr/install_test.go`
- `internal/herdr/mod/board.js`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/main.js`
- `internal/herdr/mod/panel.js`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: no checks ran; skipped: lint (no matching files), test (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
