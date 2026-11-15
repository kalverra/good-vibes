---
slug: herdr-native-inspector
run: 20261115-110025-herdr-native-inspector
outcome: done
generated: 2026-11-15T12:03:31Z
---

# Run summary: herdr-native-inspector

## Outcome

- Status: done
- Branch: herdr-native-inspector
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 4
- Duration: 59m34s
- Cost: $0.78
- Fresh input tokens: 910302
- Cache read tokens: 44972060
- Cache write tokens: 0
- Output tokens: 198931

| Model | Tokens | Cost |
| --- | ---: | ---: |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 46081293 | $0.78 |

## Phases

### Phase 1: Put the native agent grid in the run tab

Tasks:

- [x] Open new desktop-app grids beside the located run pane with stable, location-aware slot topology and placeholder-only cleanup, with slot-label validation and repair for every slot including slot 0. Persist `run_tab`, carry it through a versioned status feed, and teach the panel's worktree selection, claiming, renaming, and cleanup to distinguish shared tabs from legacy separate walls without using the worktree-cwd heuristic for shared tabs. Cover creation failure, old-record resume, same-tab reuse, complete/partial slot loss, and panel ownership with unit and mod tests. Amend `ARCHITECTURE.md`'s **Herdr integration** section to assign live agent output to native Herdr panes and run status to good-vibes, and update the affected Herdr guide behavior.
- [x] Wrap slot replacement in focus snapshot and best-effort restoration while keeping placement nonfatal and memoized. Prove fresh sessions, continued turns, warm-spare adoption, dropped roles, final-gate roles, and parallel lane roles keep their existing run semantics and stable slots, including closed-slot recovery and no-app fallback. Update the Herdr guide's focus, resume, and agent-discovery sections for both grid locations.

Phase totals: 2 checkpoints, 40m49s, $0.51, 32105667 input / 129780 output / 31553744 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Render hosted run status without an empty inspector

Tasks:

- [x] Select the status-only composition for desktop Herdr through a small CLI predicate, leaving headless and legacy multiplexer dashboards unchanged. Reuse the plan, lanes, roster, gates, Event Log/Usage, responsive row budgets, and inline verification details. Scope inspector-only decorations and keys away from hosted mode. Cover target selection, wide, compact, resized, active-gate, failed-check, picker, cancellation, and completion states with rendering and interaction tests.
- [x] Docs: update the orchestrated-run concept, command reference, and implementation configuration reference for same-tab native inspection, the hosted dashboard's layout and key differences, display-failure fallback, and the unchanged headless Live Inspector. Align the Herdr guide's dashboard and panel instructions with the final behavior.

Phase totals: 2 checkpoints, 18m45s, $0.27, 13776695 input / 69151 output / 13418316 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Select the status-only composition for desktop Herdr through a small CLI predicate, leaving headless and legacy multiplexer dashboards unchanged. Reuse the plan, lanes, roster, gates, Event Log/Usage, responsive row budgets, and inline verification details. Scope inspector-only decorations and keys away from hosted mode. Cover target selection, wide, compact, resized, active-gate, failed-check, picker, cancellation, and completion states with rendering and interaction tests.

- `DashboardOptions.HostedAgents` selects a status-only composition. The CLI sets it through one predicate,
  `hostedAgents(cfg, environ)`, which is true only when the resolved runner is `herdr` and `herdr.Detect` reports
  `TargetCore`. Headless runs, desktop headless, plain output, and Herdr in the legacy multiplexer keep the old dashboard.
- Hosted wide and medium frames reuse `renderMasterPane` at full width: header, plan, active lanes, Roster & Gates, Event
  Log or Usage, and the shared row budgets. `renderMasterPane` now takes an optional verification block and reserves rows
  for it between the roster and the bottom drawer, so running checks keep their names, elapsed time, log filename, and
  failed tails instead of moving to an inspector that no longer exists.
- Hosted compact frames reuse `renderCompact`: the compact plan, lane rows, one-line agent list, inline verification block,
  and an activity-only drawer. No Live Inspector divider, Focus Mode minimap, or inspector scrolling appears at any size.
- Agent cards drop the pin star and numeric hotkey in hosted mode; the compact agent list does the same. Hosted keys are
  limited to `u`, `q`, and `ctrl+c`; `a`, `v`, `f`, `j`/`k`, arrows, `esc`, and `1`-`9` neither change inspector state nor
  print attach errors, and their footer hints disappear. Role picking, usage toggling, cancellation, and the completion
  hold still work.
- Tests cover the CLI boundary, wide through 40-column and 19-line layouts (including the 80x20 boundary), in-place
  resizing, active and failed checks with tails and ordering, picker delivery, cancellation, completion plus hold,
  inspector-key isolation, and decoration removal. Existing headless inspector tests are unchanged.

### Task 4: Docs: update the orchestrated-run concept, command reference, and implementation configuration reference for same-tab native inspection, the hosted dashboard's layout and key differences, display-failure fallback, and the unchanged headless Live Inspector. Align the Herdr guide's dashboard and panel instructions with the final behavior.

- `docs/concepts/orchestrated-runs.md` now separates the hosted dashboard from the headless one: the run-terminal tab and
  slot grid, the full-width plan/lanes/roster/verification/Event Log layout, the compact activity-only drawer, the
  `u`/`q`/`ctrl+c` key set, the failed-wall fallback, and the unchanged headless Live Inspector and Focus Mode.
- The same concept doc updates the run's worktree story: a current run owns no worktree space, the panel selects its tab,
  and only an older `run_tab`-less wall keeps the claimed-space lifecycle.
- `docs/reference/commands.md` gained the hosted dashboard and key differences in its dashboard section, plus the
  same-tab slot layout and display-failure fallback in the `implement` reference.
- `docs/reference/config.md` explains the `implement.ui`, `implement.runner`, and `herdr.app` interaction: when a run gets
  the status-only dashboard, when it keeps the Live Inspector, and what a failed wall does.
- `docs/guides/herdr.md` aligns the panel and layout instructions with the final behavior, including the status-only
  dashboard, its keys, the compact layout, and the fallback. `GLOSSARY.md` defines **Hosted dashboard**.

## Final gate

- Rounds used: 0; verify failures: 0
- Final verify: passed
- Open issues: none
