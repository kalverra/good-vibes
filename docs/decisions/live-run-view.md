---
id: adr-live-run-view
title: Show live agents and validation in the run view
type: decision
summary: Make the run's agents the main view, put them where the work is, and make validation a first-class step.
area: tui
replaces: [adr-herdr-board]
closed: "2026-11-11"
---

# Show live agents and validation in the run view

## Context

A run is hard to watch. Three views show it, and none shows the work itself.

- **Plain terminal.** A TUI dashboard. It works, and it stays.
- **Herdr app.** A side panel, a full-tab board, and a worktree space. They overlap, and each leaves a gap.

Today's Herdr shape:

```mermaid
flowchart LR
    Run[run terminal] --> Panel[side panel<br/>changes + phase stream]
    Run --> Board[board takeover<br/>same data as the panel]
    Run -.sub-agents, no pane.-> Agents[worker + reviewers<br/>only in the agents list]
    Run --> WT[worktree space<br/>blank shell]
    Verify[validation checks] -.one word: 'verify passed'.-> Panel
```

What hurts:

1. **The board repeats the panel.** It draws the same feed: phases, stage, usage. It adds a second place to look and a
   pile of state to keep right (auto-open, zoom, one board per run id, a closed board that must stay closed).
2. **The agents are invisible.** The worker and reviewers run as sub-agents with no pane. To see one, you peek from the
   agents list. Nothing shows all of them at once, which is the thing you most want while a run goes.
3. **Validation is hidden.** Verify runs lint, tests, and fix commands, and can fail and loop the worker. Every view
   shows at most a `verify passed` pill. You can't see which check is running, which failed, or how long it took, even
   though the gate already records each check's name, status, and duration.
4. **The worktree space is a dead end.** The run's `gv` worktree opens under its project, but its terminal is a blank
   shell. The agents are working in that folder, and the space says nothing about it.
5. **The icon is generic.** The mod icon is a terminal-with-checklist glyph, which says nothing about good-vibes.

## Goals and non-goals

**Goals:**

- Watching a run means seeing its live agents: every running worker and reviewer, side by side, as real terminals.
- Validation is a visible step in every view, with each check's state, time, and failure tail.
- The worktree space shows what is happening in it.
- Fewer views, less state. The board goes away.
- A good-vibes icon with some character (a hang-loose shaka).

**Success looks like:** start a run in the Herdr app and the run's worktree space fills with the agents that are
working, tiled and live. A validation step shows `lint ✓ · test ● 12s · build ○` in the panel and the plain TUI. When
the worker is replaced, its tile is replaced. Nothing needs to be opened by hand.

**Non-goals:**

- Redesigning the plain terminal TUI. It gets the validation row and nothing else.
- Redesigning the side panel's change card, phase stream, or the left-side agent grouping. They work.
- Changing how the orchestrator schedules phases, runs checks, or lands worktrees.
- Support for the older `herdr` multiplexer beyond what it does today.

## Decision

Make the run's agents the main view, put them where the work is, and make validation a first-class step.

```mermaid
flowchart LR
    Run[run terminal] --> Panel[side panel<br/>queue, history, progress]
    Run -->|labels each agent| WT[worktree space<br/>live agent wall]
    WT --- Agents[worker + reviewers<br/>as real panes]
    WT --- Watch[watch pane<br/>run + checks]
    Checks[validation checks] --> Feed[status feed<br/>per-check state]
    Feed --> Panel
    Feed --> TUI[plain TUI]
    Feed --> Watch
    Board[board takeover]:::gone
    classDef gone stroke-dasharray: 4 4,opacity:0.5
```

**Before:** the board mirrors the panel; agents have no pane; the worktree space is a blank shell; verify is one pill.
**After:** the board is gone. The binary starts each worker and reviewer where Herdr can tile them, and the run's
worktree space shows them as a live wall. The feed carries each check's state, and the panel, the TUI, and the wall all
draw it.

**The wall is native panes, not a mod.** Herdr offers two ways to show many live terminals. A mod can open a window of
terminal blocks, which floats over the app and needs mod code to follow agents. Or terminals can simply be panes in a
tab, which Herdr already tiles, zooms, focuses, and drags. We take the second. Herdr puts any terminal labeled with a
space and tab into that tab as a pane, so the binary places each agent by labeling the `hc run` it already makes. The
binary already starts every agent, so it is the right place to decide where each one lands, and code does the
deterministic work.

The run opens the wall itself. Its first pane runs `good-vibes watch` for the run, which shows the run and its checks
and keeps the space alive while agents come and go. The space exists whether or not the panel ever loaded, which today
decides whether a board or worktree space opens at all. The first design task is a spike on how Herdr adopts a labeled
child of the run terminal; the fallback is to keep agents as panes in the run's own tab. A parallel run shows every
lane's agents in the same wall, named by lane.

**Validation as a step.** The feed gains per-check rows (name, state, duration, failure tail) for the sequential run,
each lane, and the final gate. The panel shows the checks on the phase or gate they belong to. The TUI and the wall's
watch pane show the same row, and a failed check shows its output tail and log, so you can see why the worker was sent
back.

**Icon.** A shaka glyph replaces the mod icon. Setup registers it as good-vibes' program icon, so the run terminal and
the watch pane show it wherever Herdr draws a program, and the panel header tints it with the run state.

**Why this way:**

- *Keep the board and add the wall to it.* The board mod can't host terminals, so it would stay a second copy of the
  panel with a pane next to it. Dropping it removes the most state for the least loss.
- *A mod-drawn window of terminals.* It floats, has to be repositioned and closed by hand, and duplicates what pane
  tiling already does.
- *Show the wall in the run's own tab.* It is the fallback. The worktree space is better because its Files and Changes
  panels sit beside the wall and the space stops being blank.
- *Let the panel open the space, as it does today.* That only works while a panel showing the right project is loaded,
  and it needs shared state to avoid opening twice. The run knows its own worktree and agents.

**Why `hard`:** the work turns on how Herdr places terminals, how agents are labeled and replaced each task, and
parallel lanes. Nothing documents those interactions fully, so it needs a spike and careful reasoning about terminal
lifecycle across several modules (runner, feed, panel, TUI) so the views stay in agreement.

## Consequences

Watching a run in the app now means watching the run's worktree space. Its wall holds a watch pane and every worker and
reviewer as a real pane. A replaced agent lands back in the same tab, parallel lanes share the wall and differ by
`-phase<n>`, and a stopped run keeps its panes so a blocked agent can be answered where it stands. The space is no
longer a blank shell, and it opens whether or not a panel is loaded.

The board is gone, and with it the auto-open, zoom, one-board-per-run record, and the second copy of the panel's feed.
The panel is the only other view, and it is still a view over the feed.

Validation is now a row of checks in every view: pills in the panel, the check line in watch, the dashboard chip, and
the plain log line. Each row carries a name, state, elapsed time, and, for a failure, a log path and an output tail.
`Cursor.Verify` stays as the one-word summary, so an older record still reads.

The agreement rule held. The gate reports progress, the lane writes `CheckState` rows into `state.json` under the run
lock, `runview` maps them (canceled, elapsed), and feed version 6 carries them to the panel. Nothing new reads a run
file from JavaScript.

Harder: the wall rests on undocumented Herdr adoption behavior. `OpenWall` proposes ids, starts the watch pane, and
reads the adopted ids back for five seconds; miss that window and the run warns once and falls back to sub-agents.

Each check saves twice and every save takes the run lock, so parallel checks and parallel lanes serialize on it.

A run with three lanes can fill thirteen panes. Herdr owns tiling, a replaced agent can land in a different tile, and
the person has to zoom.

The feed is version 6, so an installed panel from before this change refuses it until `good-vibes herdr setup` runs.

The panel closes the wall space after the worktree goes, but only while a panel renders. A run resumed without one can
leave its space behind until someone opens the panel again.

## Alternatives considered

- **A mod-drawn window of terminals.** Rejected. It floats over the app, has to be positioned and closed by hand, needs
  mod code to follow agents, and duplicates what pane tiling already does.
- **Keep the board and add the wall beside it.** Rejected. The board mod cannot host terminals, so it would remain a
  second copy of the panel's data with the most state and the least gain.
- **Let the panel open the space and pass its id back.** Rejected. It only works while a panel showing that project is
  loaded, and it needs shared state to avoid opening twice. The run knows its own worktree and agents.
- **`herdr-app do space.new` from the binary.** Rejected. It adds a second CLI dependency and starts a shell we would
  have to replace.
- **Show the wall in the run's own tab.** Kept as the fallback and never used. The spike found that a labeled child of
  the run terminal does get a pane, and the worktree space puts Files and Changes beside the wall.
- **Report checks only when the gate ends.** Rejected. A check that is running, or one that failed while the worker is
  being sent back, is exactly what a person wants to see, so the gate grew a progress callback.
- **Delete a leftover board pane outright.** Rejected. A pane a person still has in a tab would break; a notice with a
  Close button is cheap and lets the tab recover.
- **Keep the feed's pinned-project mode for the board.** Rejected. The board was its only caller, so the constructor and
  branch went with it.

## Implementation notes

- The spike picked the worktree-space branch with no compromise: against `hc` 0.1.20 and `herdr-app` 0.1.15, Herdr keeps
  proposed ids, gives a labeled child a pane, appends it on the right without taking focus, and closes it at once on
  kill-then-rm. Those findings live in the header of `internal/runner/wall.go`.
- The design said the progress callback releases the run lock before saving. The code holds `r.mu` across the row
  update, the lane copy, and the encode, because releasing first lets a parallel lane overwrite the row.
- `Run.Wall` is `*herdrrunner.Wall`, not a locally declared type, so the record and the wall cannot drift. There is no
  import cycle.
- `runview.LoadAt` is new so tests can pin the clock. A `running` row read on a run that is not running is reported as
  `canceled`. `CheckLine` has no canceled glyph, so watch draws the queued `○` rather than a word.
- A seeded verify emits `EventCheck` as well as saving, so a dashboard that attaches mid-verify sees queued rows. The
  plain log still prints `verify passed` or `verify failed` when a verify has no configured checks.
- A run or lane whose saved state predates checks keeps its one-word verify pill until its next verify seeds rows.
- `--width 0` now means auto, and every animated watcher uses the terminal width, not just a held one.
- The wall's rename repeats each render until Herdr reports the space named. Two panels converge on one name instead of
  racing a stored flag.
- Only the panel clears `good-vibes.boards`; a tab holding just the board notice keeps the unused key. Nothing reads it.
- `checkTimeout` rose from 30s to 90s, and `TestCheckEmbeddedMod` skips the isolated checker's "did not connect"
  failure. `herdr-app check` could not run in this session, so the mod is validated by source review only.
- `programs.json` is re-encoded with `MarshalIndent`, so every other program survives as raw JSON but key order and
  whitespace change. Invalid JSON warns and is left byte-for-byte alone; a write failure fails setup before
  `herdr.app = "on"` is written.
- `AppHome` is now the one home rule, and `ModDir` resolves through it so the mod and `programs.json` cannot land under
  different roots.
- `herdr remove` drops the icon entry even when the mod folder is already gone, and skips the delete when an edited mod
  refuses removal. The panel header glyph falls back to muted when no run is selected.
- Nothing visual was seen in a desktop session except the spike. The shaka's shape, its tint as a Herdr mask, and the
  header at 18px are unobserved.
- `docs/decisions/herdr-board.md` still describes the board as it was. That ADR records past behavior and was left in
  place; this change supersedes it.

## Follow-ups

- Confirm the shaka in the app with `herdr.app = "on"`: on the run terminal, the watch pane, and the panel header at
  18px.
- Merge the `programs.json` entry on the silent refresh path (`keepHerdrMod`), so an upgrade from a build without it
  gets the icon without running `good-vibes herdr setup`.
- Make explicit `good-vibes herdr setup` tolerate a checker that cannot start, so a flaky `herdr-app check` does not
  leave the mod installed and `herdr.app` unchanged.
- Fall back to the saved view for the dashboard's sequential check chip on resume, instead of waiting for the next
  `EventCheck`.
- Close a run's wall space after the worktree goes even when no panel has rendered since the resume.
- Fit or wrap the watch check line when a run has many checks; today later checks fall off the right edge.
- Revisit the crowded wall if three lanes plus reviewers prove unreadable. Pane order or a separate reviewer tab would
  need a Herdr feature.
