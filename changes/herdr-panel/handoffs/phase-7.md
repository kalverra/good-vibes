# Phase 7 handoff: Worktree spaces

## Done

- Implemented `syncSpaces(feed)` in `internal/herdr/mod/spaces.js`:
  - Opens a running run's worktree as a `gv <slug>` space once per run id. It skips the open when a space already shows
    the worktree, either through a terminal whose `cwd` is inside it or through the space's own `folder`.
  - Records the intent in the shared key `good-vibes.worktree-spaces` before calling `space.new`, so a second copy of
    the panel sees the run as taken and does not open its own space.
  - Claims the Herdr space id on a later render. A `claimed` flag stops the mod adopting a space that appears at the
    folder later, so it only ever closes spaces it opened.
  - Checks mod-opened spaces that are still live for their folder with `git rev-parse --show-toplevel` (cwd: the
    worktree), at most once per folder every 5 s with one check in flight. When the folder is gone it closes the space
    with `space.close {id, confirmed: true}` and marks the record `space: null, closed: true`.
  - Keeps the record after a close, so a run's space does not open again. A person closing the space leaves the record
    too, so it does not come back.
- Implemented `worktreeButton(run)`:
  - Returns a `Worktree` button for the run and one `Worktree p<n>` button per lane team, selecting the space already at
    that folder or opening `gv <slug>` / `gv <slug> p<n>`.
  - Lane folders are `<run.worktree>-<team>` (`p3` becomes `<slug>-p3`), matching `internal/orchestrate/group.go`.
  - Lane worktrees never open automatically, only from a button.
- Left `main.js` and `panel.js` alone; both already call `syncSpaces(feed)` and `worktreeButton(run)`.
- Verified:
  - `herdr-app check` passes on a temporary copy of the embedded mod (checking the repo folder writes the generated
    `.d.ts` and `jsconfig.json` files into it, so the copy keeps the source tree clean).
  - `go test ./internal/herdr/ ./internal/cli/` passes.
  - Live in the app, against the final code: a temporary docked fixture called the real `spaces.js` from timers (the
    person's window was not drawing frames). It opened the run space and a lane space through the same shared-record and
    `space.new` shape the button uses. Both records first showed `claimed: true` with their space ids. Removing the lane
    folder the way a group landing does made `syncSpaces` close the lane space and leave `space: null, closed: true`.
    Removing the run worktree closed the run space the same way, and later syncs did not reopen either. The fixture mod,
    its spaces, its layout blocks, and its shared keys were removed; `herdr-app status` reports no errors.

## Deviations

- The feed's `Run` has no lane worktree paths, so the mod derives a lane folder as `run.worktree` plus the role's `team`
  (`p3` becomes `-p3`). That is the convention `internal/orchestrate/group.go` writes.
- The feed's `Run` also has no change slug. The panel passes only the run to `worktreeButton(run)`, so `syncSpaces`
  caches run id to slug in module state; without a sync the space name falls back to the run id.
- The shared record is an object keyed by run id, or `<run id>/<team>` for a lane, with
  `{folder, space, claimed, closed}` values. The design says it records opened run ids; the extra fields are what let
  the mod close only its own spaces and remember a person's close.
- The "already shown" guard also accepts a space whose own `folder` equals the worktree, not only a space with a
  terminal whose `cwd` is inside it. This covers a space whose terminal has exited.
- Folder existence is read through `exec("git", ["rev-parse", "--show-toplevel"], { cwd: folder })` rather than a file
  API. It rejects when the folder is missing, and a worktree is always a git checkout.
- The live check drove `syncSpaces` from fixture timers, not panel renders and not a click. The window's last frame was
  stale from an earlier session, so no visual check was possible. The Worktree button tree did load and render under
  `herdr-app check`, but its click handler and the space's branch/diff header were not seen live.
- The live check used plain `git init` folders, not linked worktrees, so Herdr's nesting, branch, ahead/behind, and diff
  display were not exercised. Herdr nests linked worktrees by its own git logic; the mod only passes the folder.

## Open issues

- Lane path derivation is a string convention. If lane worktree naming changes, the lane buttons point at a missing
  folder. A later feed change could carry lane worktrees explicitly.
- A landed lane keeps its `Worktree p<n>` button until the whole group ends, because the feed still lists that lane's
  roles. Clicking it opens a missing folder and Herdr shows its launch error. The feed has no per-lane landed state.
- The run `Worktree` button also stays for a done run whose worktree good-vibes removed. The render path has no
  synchronous way to know the folder is gone.
- `git rev-parse` runs for every live mod-opened space at most every 5 s while the panel renders. That is fine for a
  handful of runs; if many spaces stay open, cache the answer or check a file instead.
- The shared record keeps one entry per opened run or lane indefinitely, with `closed: true` and no space, so a closed
  space does not reopen. It grows slowly. A later change could prune records for runs the feed no longer lists once
  their folder is gone.
- Automatic opening only records spaces the mod itself opened. If a person opens the worktree space themselves and
  closes it while the run is still running, the next panel sync opens it again.
- The design's live checks still need a person in front of a drawing app window: the `gv <slug>` space nested under its
  repo, branch and diff counts, and closing a mod-opened space by hand staying closed.

## Files touched

- `internal/herdr/mod/spaces.js`
- `changes/herdr-panel/handoffs/phase-7.md` (new)

## Next-phase notes

- Phase 8 docs must cover:
  - A running run's worktree opens automatically as a `gv <slug>` space; lane worktrees open only from the Worktree
    buttons.
  - The space closes when good-vibes removes the worktree, and the warning not to use Herdr's Remove worktree on a live
    run.
  - `good-vibes.worktree-spaces` is mod state. Setup and remove do not need to touch it; a stale record only stops one
    run id from opening again.
- Keep the mod's lane folder rule (`<worktree>-p<n>`) in step with `internal/orchestrate/group.go` and
  `gitx.RemoveLaneWorktrees` if either changes.
- No Go code changed, so the install tests still expect the same seven embedded mod files.

## Run log

- Mode:
- Checkpoints: task-11
- Verify: passed
- Rounds used: 1 of 2
