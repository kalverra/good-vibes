# Phase 1: Phase 1: Put the native agent grid in the run tab

## Done

### Task 1: Open new desktop-app grids beside the located run pane with stable, location-aware slot topology and placeholder-only cleanup, with slot-label validation and repair for every slot including slot 0. Persist `run_tab`, carry it through a versioned status feed, and teach the panel's worktree selection, claiming, renaming, and cleanup to distinguish shared tabs from legacy separate walls without using the worktree-cwd heuristic for shared tabs. Cover creation failure, old-record resume, same-tab reuse, complete/partial slot loss, and panel ownership with unit and mod tests. Amend `ARCHITECTURE.md`'s **Herdr integration** section to assign live agent output to native Herdr panes and run status to good-vibes, and update the affected Herdr guide behavior.

- A new desktop-app wall now splits the run terminal's pane right for slot 0 and lays the rest of the grid out beside it
  in the run's own tab. `Wall.RunTab` (JSON `run_tab`) records the location; nothing opens a `gv-*` space or calls
  `hc run` for a placeholder any more. Placeholders carry the existing `gv.run`, `gv.change`, and `gv.role=slot` labels.
- Slot topology is location-aware: `runTabShape` stacks the first column up to three rows before starting a second
  column (two slots are one column of two rows), and construction, growth, neighbor lookup, and repair all share it.
  Legacy walls keep their two-column rows.
- Resume validates every saved placeholder with both `gv.run` and `gv.role=slot`, so the run terminal and agents are
  never taken for slots; every dead slot is repaired in place, slot 0 included, and a fresh grid opens only when no
  placeholder survives. Creation and repair clean up only the placeholders that attempt created, in reverse order.
- The feed is version 8 with `wall.run_tab`, and a test pins the embedded panel's `FEED_VERSION` to it, so a bump cannot
  leave the panel refusing its own binary. The panel's `spaces.js` derives no owned worktree space for a shared-tab
  wall, so it never claims, renames, watches, or closes the run's own space; the Worktree button selects the recorded
  space and tab directly, without the worktree-cwd lookup or an ownership record. Legacy walls and lane worktrees are
  unchanged.
- `ARCHITECTURE.md`'s Herdr integration now assigns live agent output to native Herdr panes and run status to
  good-vibes, and `docs/guides/herdr.md` describes the same-tab grid, resume repair, the Worktree button, tab closure,
  and the legacy worktree-space behavior. `docs/reference/commands.md` carries the new feed version and `run_tab` field.

### Task 2: Wrap slot replacement in focus snapshot and best-effort restoration while keeping placement nonfatal and memoized. Prove fresh sessions, continued turns, warm-spare adoption, dropped roles, final-gate roles, and parallel lane roles keep their existing run semantics and stable slots, including closed-slot recovery and no-app fallback. Update the Herdr guide's focus, resume, and agent-discovery sections for both grid locations.

- `Grid.Show` now reads `herdr-app status` after the memo check and before any slot claim, growth, or repair. The snapshot
  holds the selected `space`, `tab`, and `focused_pane`; after `terminal.show` succeeds, only the fields that differ are
  restored in space → tab → pane order. Being already on the target pane issues no restore commands.
- Focus work stays inside the grid lock. A snapshot failure skips the placement without touching the slot table; a missing
  `herdr-app` still disables the grid so later turns fall back to sub-agents. A failed restore leaves the visible agent,
  its claim, its memo, and the saved wall intact, and returns a warning error without disabling the grid.
- `TestGridShowRestoresFocus` covers another space, another tab, another pane, the target pane, and the memo path
  (no snapshot or restore on a repeat show). Separate tests cover snapshot failure, show failure, restore failure, and a
  rebuilt closed slot that still restores focus afterward.
- `TestGridStableSlotsAcrossReplacementsDropsAndFinalRoles`, the extended warm-spare and continued-turn tests, and the
  existing lane race pin stable panes while focus restoration runs. They prove replacements keep their slot, warm spares
  wait unplaced and restore on adoption, dropped roles free their slot, final roles reuse it, parallel lanes keep distinct
  slots, and a restore failure does not change the turn result.
- `docs/guides/herdr.md` now has a **Focus while agents are placed** section, a resume paragraph that restores the previous
  view, and agent-discovery text for both the shared run tab and the legacy separate-space wall.

## Deviations

### Task 1

- The design's phase-1 sentence says "with unit and mod tests". The panel's space policy lives in JavaScript, and the
  only existing mod check is `herdr-app check`. `internal/herdr/mod_spaces_test.go` loads the embedded `spaces.js` with
  stubbed `herdr`, `gpui-kit`, and `gpui-base` modules under `node`, so claiming, selection, and cleanup are tested
  behaviorally; it skips when `node` is not on `PATH`. `TestCheckEmbeddedMod` still gates the installed mod.
- `docs/reference/commands.md` is nominally a phase-2 doc, but its `status --json` example pinned version 7 and a wall
  without `run_tab`, which this change makes wrong. Only the version, the wall example, and one sentence changed.
- `internal/orchestrate/agent_verify_test.go` had a pre-existing `unparam` failure (`runAgentVerify` returned an unused
  string). The lint gate cannot pass with it, so the helper now returns only `error` and its two callers were adjusted.
- A dead slot in a later row now repairs by splitting the row above's first slot down (`splitNeighbor`), not the nearest
  previous slot. That keeps rebuilt rows as bands of the saved shape; the old behavior was only used by repair, and the
  legacy wall's two-column row is unchanged.

### Task 2

- The design says the snapshot happens before `terminal.show`. It actually runs before slot claim/growth/repair as well,
  so a failed snapshot leaves the wall topology untouched instead of only skipping the show. This keeps one rule — no
  snapshot, no app mutation — and matches the verification requirement that a failed snapshot means no show.

## Open issues

### Task 1

- Focus snapshot and restoration around `terminal.show` are the next task: `terminal.show` still steals focus to the
  target space, tab, and pane, so a placement during a fresh session or resume moves the person's view.
- `pane.split` runs the placeholder in the target pane's folder, which is the run tab's folder (the project), not the
  run worktree. Placeholder panes therefore show the project branch until an agent is shown; the run worktree is still
  the agents' `--cwd`.
- A resumed same-tab wall keeps its recorded space and tab even when the person resumed from another terminal. That is
  the designed trade-off, but the panel's Worktree button is the only in-app way back to it.
- The dashboard still reserves rows for an empty Live Inspector on hosted runs. Phase 2's status-only composition
  removes it.

### Task 2

- The focus tests use a fake `herdr-app`. Real-app behavior (including a fast manual switch during the swap) still needs
  the real Herdr pass in the design's verification section. If flicker remains, request a non-focusing `terminal.show`
  rather than adding polling or delays.
- A partial `herdr-app status` reply restores only the fields it reports; an empty field is not guessed. That keeps a
  partial reply from selecting an unrelated space or pane.
- The dashboard still reserves rows for an empty Live Inspector on hosted runs; the status-only composition is phase 2.

## Next-phase notes

### Task 1

- `Grid.Show` reads `g.wall.RunTab` from the saved wall to pick its shape. Anything that constructs a `Wall` for a
  same-tab grid must set `RunTab: true`; a legacy fixture must leave it false.
- `wallShape(runTab, n)`, `runTabShape`, `splitNeighbor(slots, idx, rows)`, and `liveNeighbor(slots, idx, rows)` are the
  shared topology helpers. `Shape` tests pin the legacy widths; `TestRunTabShape` pins the same-tab widths.
- The focus work belongs in `Grid.Show`: snapshot `space`, `tab`, and `pane` from `herdr-app status` before
  `terminal.show`, restore only the fields that differ, and keep every failure nonfatal. `herdr-app status` is not used
  by the runner yet.
- The panel's same-tab detection is `entry.wall.run_tab`. Do not add a worktree-cwd probe for it: native agent panes
  report the worktree folder from inside the project space.

### Task 2

- Every placement path already goes through `Grid.Show`, so no other call site needs snapshot logic. Do not add a second
  snapshot around `coreHost.place`.
- `wallFakeApp.statusState` defaults to empty fields, which makes old tests issue no restore calls. Set it when a test
  needs to exercise focus restoration.
- Focus restore helpers live on `appClient` (`status`, `snapshot`, `restoreFocus`); `focusSnapshot` and `appStatus` are
  convertible, so adding a status field means updating both types together.

## Files touched

- `ARCHITECTURE.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/main.js`
- `internal/herdr/mod/spaces.js`
- `internal/herdr/mod_spaces_test.go`
- `internal/orchestrate/agent_verify_test.go`
- `internal/orchestrate/checks_test.go`
- `internal/orchestrate/wall_test.go`
- `internal/runner/grid.go`
- `internal/runner/grid_test.go`
- `internal/runner/wall.go`
- `internal/runner/wall_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint reused, test reused, docs reused; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
