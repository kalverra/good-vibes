# Phase 6 handoff: Act from the panel

## Done

- Added the panel's action row in `actions.js`:
  - **Run** appears on a designed change with no run. It opens
    `tab.new {name: "gv <slug>", folder: project, argv: ["good-vibes", "implement", slug]}`.
  - **Resume** appears on a stopped or failed run. It looks up the run's recorded terminal and, when that terminal is
    live, idle, running a shell, and not an agent, sends the feed's exact `resume` command with `hc send`. Otherwise it
    opens a new `gv <slug>` tab with the resume argv.
  - A failed `hc send` posts an error notification instead of failing silently.
  - Run and Resume share one row and one local `button()` helper; Run is the primary style, the rest are secondary.
- Added the document buttons in `actions.js`:
  - **Design** appears for `designed`, `implementing`, and `done` changes that have a design path.
  - **Handoff** appears once the feed carries a handoff path; **Review** appears when the run has a review file.
  - Each opens `pane.split {direction: "right", mod: "good-vibes", props: {file}}`.
- Replaced the `document.js` stub with the real Document view:
  - Reads its `file` prop, renders with `TextView.markdown`, and reloads when the file's folder changes through
    `watchFolder`.
  - Drops a leading BOM and YAML front matter, caps reads at 400,000 characters, and reports missing, binary,
    unreadable, and still-loading states.
  - Shows a small header with the file name and its folder.
- Verified with `herdr-app check internal/herdr/mod`. A temporary copy of the mod that forced the Document view against
  the real `changes/herdr-panel/design.md` also passed the check. `go test ./internal/herdr/` passes.

## Deviations

- The design wrote the send as `hc send <terminal> "<run.resume>\n"`. `hc send` already pastes the text and presses
  Enter, so the command is passed without a trailing newline. The design's approach now says this.
- Resume is offered only for `stopped` and `failed` runs. The design did not name a trigger; a `running` run still owns
  its agents, and a `done` run has nothing to continue.
- Design is hidden until the change has a design, so a proposed change does not get a button that opens a missing file.
  Handoff and Review are gated by the feed's paths.
- The Document view strips leading YAML front matter. `TextView.markdown` has no frontmatter support, and Herdr's Files
  panel strips it for the same reason; otherwise proposal and design metadata renders as a heading and rule. The
  design's Document bullet now records this.
- The Document view stops watching if its folder disappears and does not retry. Reopening the view picks up a folder
  that comes back.
- A failed `hc send` now notifies the person. The design did not ask for feedback on that path.

## Open issues

- Nothing in this phase has been checked in a live Herdr window with a matching `good-vibes` binary. `herdr-app check`
  proves the mod loads and renders; it does not exercise a click.
- `pane.split` without a `pane` splits the focused pane. The panel is a docked or layout mod block, so if clicking it
  leaves focus on that block rather than a model pane, the implicit split can fail. Check Design from the panel's docked
  position. If it fails, pass the run's pane (`panes().find((p) => p.terminal === run.terminal)?.pane`) for run-backed
  buttons and the panel's own `props().pane` otherwise. The bare command is what the design specifies.
- `idleShell` trusts `terminal.program.shell`. If the app reports the exited run terminal as another program after a
  stop, Resume falls back to a new tab. That is safe, but not the one-click resume the panel promises.
- The Design button is hidden for a change at status `accepted` (proposal accepted, design not marked yet) even if a
  design file happens to exist.
- The design's blocked-flow bullet says the highlighted row has a Resume button. The implementation keeps Resume on the
  run card just below the highlighted team row; the row itself is click-to-peek and the card's Resume uses the run's
  saved terminal. This is the same click count but not literally a button in the row.

## Files touched

- `internal/herdr/mod/actions.js` — Run, Resume, Design, Handoff, Review, and the shared action row
- `internal/herdr/mod/document.js` — the Document view
- `changes/herdr-panel/design.md` — corrected the Resume send and Document frontmatter details
- `changes/herdr-panel/handoffs/phase-6.md` (new)

## Next-phase notes

- Phase 7 owns `spaces.js`; `panel.js` still calls `worktreeButton(run)`, and `main.js` still calls `syncSpaces(feed)`.
  The Worktree control is a separate card child, not part of `runButtons`; keep it that way to avoid two phases editing
  the same action row.
- The `button()` helper in `actions.js` is module-local. Export it if `spaces.js` wants the same styling.
- `main.js` already selects the Document view from `props().file`, so another document prop needs no entry-point change.
- Phase 8 docs should describe Run and Resume, the document buttons, and the viewer updating as its folder changes. No
  user-facing doc needs the `hc send` newline detail.
- For live checks, put the matching `good-vibes` binary on the app's `PATH` first; the phase 4 and 5 notes still apply.

## Run log

- Mode:
- Checkpoints: task-9, task-10
- Verify: passed
- Rounds used: 1 of 2
