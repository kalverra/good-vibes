# Phase 3 handoff: Drop the board and follow the wall in the panel

## Done

- Deleted `internal/herdr/mod/board.js` and `internal/herdr/mod/boards.js`, along with the Board view and the
  **Board** button in `panel.js`. `main.js` now renders a pane opened with `{ board }` props as a `BoardNotice`: one
  line, `The board is gone. Agents and checks are in the run's worktree space.`, and a **Close** button that calls
  `pane.close` with the pane when Herdr supplies one. The panel clears the shared `good-vibes.boards` record on its
  first render, and nothing writes that key again.
- `feed.js` dropped its pinned-project constructor, which only the board used. The panel's feed always follows the
  active space now. `feed.js` still knows version 6 from Phase 2.
- The feed's `Run` gained `Wall{space, tab, terminal}`, mapped from `state.json` and null outside the app. The feed test
  asserts the running fixture's wall and a nil wall on an app-less run, and the golden file and fixtures carry it.
- `spaces.js` follows the wall: `syncSpaces` no longer calls `space.new` for a running run. It finds `run.wall.space`
  among the live spaces, records it under the run id as `claimed`, and renames it `gv <slug>` while Herdr still reports
  it unnamed. The existing `checkGone` path still closes a claimed space after `good-vibes` removes the worktree, and
  keeps a `closed` record so a lane space does not reopen. The telemetry strip's **Worktree** button selects the live
  wall; a run with no live wall keeps the old `space.new` at the worktree folder, and lane buttons are unchanged.
- `implement` prints `Agents and checks are in the run's worktree space.` for a plain run in the desktop app.
- `panel.js` draws one pill per check on the sequential strip, on each lane card, and on the Final gate card. A pill
  carries the glyph (`○ ● ✓ ✗ –`), the check's name, and whole seconds for a running, passed, or failed check, toned
  working, done, blocked, or muted. The sequential strip keeps its `verify n/m` failure count and drops the one-word
  verify pill when rows exist. The final gate reads `gate.checks`, not the cursor's rows.
- `checkLogDocument` in `actions.js` opens a failed check's `log` in the Document view with `{ plain: true }`.
  `document.js` accepts the `plain` prop, skips the frontmatter strip, and wraps the text in a code fence longer than
  the longest backtick run in it, so a log cannot close its own fence.
- Docs: `docs/guides/herdr.md` lost **The run board** and now describes the telemetry strip, phase card, Final gate
  card, Actions, Worktree spaces, layout, and plain-run pointer in terms of the wall and the check pills. The page no
  longer mentions a board outside the `{ board }` notice.
- `herdr-app check internal/herdr/mod` passes. `golangci-lint run` and `go test ./...` pass.

## Deviations

- **A lane card keeps the one-word verify pill when it has no rows.** The design said pills replace each lane card's
  verify pill outright. Older saved state has a `verify` word and no `checks`, so a lane falls back to
  `verify passed` / `verify failed` until its next verify seeds rows. New runs always show pills. Added a parenthetical
  to the design's panel sentence.
- **The wall feed lost its pinned-project mode entirely.** Removing the board removed the only caller of
  `new Feed(project)`. The constructor and the `pinned` branch are gone rather than left unused; a future view that
  wants a pinned project would have to add it back.
- **The wall rename is not a single-shot flag.** `syncSpaces` issues `space.rename` on each render while Herdr reports
  the wall unnamed. Herdr flips its own `named` after the first lands, so the repeated calls converge, and two panels
  rendering at once cannot race a shared flag. The design's "once" describes the observable result, not a stored bit.
- **The notice does not clear the boards record.** Only the panel view calls `clearBoards`, so a tab that holds just a
  leftover board pane still has `good-vibes.boards` in shared state. Nothing reads it, and opening the panel clears it.

## Open issues

- The feed is version 6, so an installed panel from before Phase 2 refuses it until `good-vibes herdr setup` runs
  again. `herdr-app check` validates the source mod, not the copy setup installed.
- The wall space is only recorded while the panel renders and the run is `running`. A run resumed without a loaded
  panel still opens its wall from the binary, but no one closes that space if the worktree is later removed until a
  panel shows the run again.
- A person who renames the wall space keeps that name: `wall.named` stays true, so the mod never overwrites it.
- Check pills carry no tail. The watch pane and the log file hold the output; a pill only opens the log.
- `checkDuration` shows whole seconds only for running, passed, and failed rows. Queued, skipped, and canceled rows
  match the Go `CheckLine` and show no time.

## Next-phase notes

- Phase 4 owns `mod/icon.svg`, the `programs.json` merge in `herdr setup`, its deletion in `herdr remove`, and the
  panel header glyph. The header is `panel.js` `header()`; add the shaka there tinted with the selected run's status.
- Setup already validates the installed mod with `herdr-app check` when the binary is on `PATH`. Keep the
  `programs.json` write in the app home, not inside the mod folder, so the check sees only mod files.
- Nothing writes `good-vibes.boards` anymore. Phase 4 should not reintroduce shared state for the icon.
- The docs phase 4 needs is the setup section of `docs/guides/herdr.md`; the wall and pill paragraphs are current.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `internal/cli/herdr_test.go`
- `internal/cli/implement.go`
- `internal/feed/feed.go`
- `internal/feed/feed_test.go`
- `internal/feed/testdata/document.golden.json`
- `internal/feed/testdata/project/good-vibes-runs/20261102-100000-running-change/state.json`
- `internal/herdr/install_internal_test.go`
- `internal/herdr/install_test.go`
- `internal/herdr/mod/actions.js`
- `internal/herdr/mod/board.js`
- `internal/herdr/mod/boards.js`
- `internal/herdr/mod/document.js`
- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/main.js`
- `internal/herdr/mod/panel.js`
- `internal/herdr/mod/spaces.js`

## Run log

- Mode: 
- Checkpoints: task-7, task-8, task-9
- Verify: verify passed: docs 200ms; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 0
