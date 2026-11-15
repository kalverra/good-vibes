# Task 1 handoff

## Done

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

## Deviations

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

## Open issues

- Focus snapshot and restoration around `terminal.show` are the next task: `terminal.show` still steals focus to the
  target space, tab, and pane, so a placement during a fresh session or resume moves the person's view.
- `pane.split` runs the placeholder in the target pane's folder, which is the run tab's folder (the project), not the
  run worktree. Placeholder panes therefore show the project branch until an agent is shown; the run worktree is still
  the agents' `--cwd`.
- A resumed same-tab wall keeps its recorded space and tab even when the person resumed from another terminal. That is
  the designed trade-off, but the panel's Worktree button is the only in-app way back to it.
- The dashboard still reserves rows for an empty Live Inspector on hosted runs. Phase 2's status-only composition
  removes it.

## Next-phase notes

- `Grid.Show` reads `g.wall.RunTab` from the saved wall to pick its shape. Anything that constructs a `Wall` for a
  same-tab grid must set `RunTab: true`; a legacy fixture must leave it false.
- `wallShape(runTab, n)`, `runTabShape`, `splitNeighbor(slots, idx, rows)`, and `liveNeighbor(slots, idx, rows)` are the
  shared topology helpers. `Shape` tests pin the legacy widths; `TestRunTabShape` pins the same-tab widths.
- The focus work belongs in `Grid.Show`: snapshot `space`, `tab`, and `pane` from `herdr-app status` before
  `terminal.show`, restore only the fields that differ, and keep every failure nonfatal. `herdr-app status` is not used
  by the runner yet.
- The panel's same-tab detection is `entry.wall.run_tab`. Do not add a worktree-cwd probe for it: native agent panes
  report the worktree folder from inside the project space.
