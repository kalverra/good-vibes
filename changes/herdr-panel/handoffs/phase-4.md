# Phase 4 handoff: Panel and team rows

## Done

- Replaced the install stub with the real panel entry point:
  - `main.js` picks the panel view when there is no `file` prop, the document view when there is one, and calls
    `syncSpaces(feed)` from the panel path.
  - `feed.js` finds projects from `gv.project` labels on live terminals and the git top of local spaces outside
    `.good-vibes/worktrees`, runs `good-vibes status --json`, and skips folders that are not good-vibes projects.
  - The feed refuses an unknown schema version with a `good-vibes herdr setup` hint. It watches a project's
    `.good-vibes/` and `changes/` folders with a 500 ms debounce, keeps a 15 s timer as fallback, and coalesces
    overlapping refreshes.
  - `panel.js` lists every change with slug, title, status, and a TODO progress bar. Proposed changes say they wait for
    accept. Multiple projects get project headers.
- Added the run card: saved run status, phase and task names, round/max, verify result, review verdict and counts,
  elapsed time, spend, branch, and the saved stop reason after a run exits.
- Added team rows:
  - One row per role, joined to live terminals by `gv.run` + `gv.role`; lane roles also match `gv.team`.
  - Rows group under `Phase N` headers when a run has parallel teams.
  - Each row shows the role, harness/model, live status color, and `not running` when no live terminal matches.
  - Clicking a row calls `terminal.peek`. The pin control toggles `terminal.pin` from `agents().pinned` without bubbling
    to the row click.
  - A role highlights when `run.pending` names it or its joined terminal is `blocked`.
  - `setAgentOrder` gets only the panel's live row addresses, and only while the panel has focus.
- Added `actions.js`, `document.js`, and `spaces.js` as stubs already wired from `main.js` and `panel.js`.
- Updated install tests for the seven embedded mod files and for the new file set when simulating an outdated install.
- Verified with `herdr-app check` and in a live Herdr window. The live window used a temporary fixture feed because the
  good-vibes binary currently on `PATH` is older and rejects `status --json`; the fixture exercised the real
  `terminals()`/`agents()` join. It confirmed the phase groups, working/idle/done colors, the blocked highlight, and the
  pin controls. The temporary mod and test space were removed and the app layout restored.

## Deviations

- The design joins a role by `gv.run` + `gv.role`. That is ambiguous for parallel lanes, where two teams share the same
  base role. The join also matches `gv.team` when the role has one.
- Project discovery skips good-vibes run worktrees by their `/.good-vibes/worktrees/` path. Other linked worktrees are
  treated as their own git tops rather than folded back into their main checkout.
- The blocked row is highlighted and click-to-peek, but the explicit Resume button remains the actions phase's work.

## Open issues

- The live panel has not yet been checked against a real feed and a real run in the app. The installed `good-vibes` on
  `PATH` in this environment is older than this worktree and lacks `status --json`. Recheck after phase 5's setup and
  `auto` runner make the matching binary the one the app runs.
- `herdr-app check` loads and renders the empty panel, but does not create a populated run card. The fixture check
  covered team-row rendering; a real run is still the useful end-to-end test.
- `run.pending` stores a base role, so with parallel lanes and no live blocked terminal, more than one row with that
  base role can highlight. A live terminal reporting `blocked` identifies the actual lane.
- A space in a linked worktree that is not a good-vibes run worktree resolves to that worktree as a separate project.
  This is harmless but can duplicate a project in the list.
- `setAgentOrder` identifies focus through the focused pane's mod name. When the panel has no pane prop, a focused
  document pane has the same mod name; the hidden panel could set the order on a timer tick while the document is
  focused. The panel's own pane prop is exact when the app supplies it.

## Files touched

- `internal/herdr/mod/main.js`
- `internal/herdr/mod/feed.js` (new)
- `internal/herdr/mod/panel.js` (new)
- `internal/herdr/mod/actions.js` (new)
- `internal/herdr/mod/document.js` (new)
- `internal/herdr/mod/spaces.js` (new)
- `internal/herdr/install_test.go`
- `internal/herdr/install_internal_test.go`

## Next-phase notes

- Keep `mod.json` as `{ "place": "right", "size": 340 }` and `main.js` as the entry point.
- Phase 5 must call `herdr.Install(c.app.Version, force)`. The embedded mod now has seven files, and the install record
  and tests rely on that count.
- `herdr-app check` is part of `internal/herdr` tests already. It skips cleanly when the tool is absent.
- The panel bottom already calls `runButtons(change, run)`; `change` has `project` attached and `run` is null for an
  unstarted change. Phase 6 should put Run and Resume there.
- The panel calls `worktreeButton(run)` for runs, and `main.js` calls `syncSpaces(feed)` on every panel render. Phase 7
  owns both.
- The Document view is selected when `props().file` is set. It currently renders nothing.
- For live panel checks, put the matching `good-vibes` binary on the app's `PATH` before judging the feed. The panel
  uses `exec` and the user's real shell environment.
- Adding a new mod folder makes Herdr dock it into the shown layout on first sight. Remove the docked block or use a
  temporary app home when testing a throwaway mod by hand.

## Run log

- Mode:
- Checkpoints: task-5, task-6
- Verify: passed
- Rounds used: 1 of 2
