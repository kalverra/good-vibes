# Phase 10: Scope the panel to the active project

## Done

- Replaced the all-projects discovery in `feed.js` with the project of the active space. It reads the focused terminal's
  folder, then the active tab's first terminal, then the space folder.
- A space whose folder is a run worktree maps back to the project that owns it, so a worktree space still shows its
  change.
- `Feed.checkProjects` refreshes when the active space moves to another project. The watchers and the 15-second timer
  still refresh the current project.
- The panel header now names the project and its change count. The per-project group headers in the list are gone,
  because one project is shown at a time.
- Removed the `gv.project`-label discovery. The runner still sets the label; other tools and people can read it.
- Updated `docs/guides/herdr.md`, the design, the proposal's changes-list feature, and the close-out.

## Deviations

- The design's panel bullet used to find projects from `gv.project` labels and every local space. That made a run in
  another project appear in the current one. The new scope is the active space only.
- Watchers from a project left behind keep running. A change there refreshes the current project, which is wasted work
  but not wrong.

## Open issues

- A background run in another project is hidden until the person switches to that project's space. A project switcher in
  the header would show it without moving.
- A space with no git project shows `no project in this space`.
- `space.folder` is only a fallback. It can point at home when a space has no terminal, which is why the terminal
  folders come first.

## Files touched

- `internal/herdr/mod/feed.js`
- `internal/herdr/mod/panel.js`
- `docs/guides/herdr.md`
- `changes/herdr-panel/design.md`
- `changes/herdr-panel/proposal.md`
- `changes/herdr-panel/closeout.md`
- `changes/herdr-panel/handoffs/phase-10.md` (new)
