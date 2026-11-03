# Phase 9: Toggle-able panel

## Done

- Set `internal/herdr/mod/mod.json` to `{ "place": "none" }`. The panel is now placed by a layout block instead of
  docking a block of its own.
- Added `icon.svg` for the tab-bar button and updated the install tests for the eighth embedded file.
- Added `claimPanel` to `main.js`. The first time the panel starts, it adds `good-vibes` to `workspace.panels` once, so
  a tab bar that reads the panel list can offer a toggle. It does not claim anything from the document view.
- `embeddedFiles` now skips files the Herdr app generates (`herdr.d.ts`, `gpui-kit.d.ts`, `jsconfig.json`, `.DS_Store`)
  so a stray `herdr-app check` in the source folder cannot land in the install record. Added the two type files to
  `.gitignore`.
- Updated `docs/guides/herdr.md` to describe the panel as a member of the side stack, with the layout block snippet.
- Updated the design's mod section, live check, and TODO, and the close-out's follow-up and limit note.
- Dogfooded in the running app: added a `good-vibes` block to `panel-body` in `main-plus`, removed the old top-level
  block, and added a **Runs** button to `tabs-plus` beside Files, Changes, and GitHub. The button shows the panel, and
  the app remembers the panel per space.

## Deviations

- The design said a tab bar toggles the panel from `workspace.panels`. A mod copy starts only when it first shows, so
  the panel cannot add itself to that list before the button exists. The dogfooding tab bar treats a `good-vibes` block
  in the layout as available and uses the list only for the per-space choice.
- `herdr setup` still does not edit layouts. A fresh install is invisible until the active layout has the block. That is
  recorded as a close-out follow-up.

## Open issues

- A fresh install has no layout block, so the panel does not appear until a person or a tool adds one. `herdr setup`
  could insert the block and clone a shipped layout first.
- The guide's block snippet assumes the layout has a `panel-body` stack. A layout without one needs a panel column
  first.
- The tab-bar button is app config, not embedded mod code, so other users need their own bar (or a key) to toggle it.

## Files touched

- `internal/herdr/mod/mod.json`
- `internal/herdr/mod/main.js`
- `internal/herdr/mod/icon.svg` (new)
- `internal/herdr/install.go`
- `internal/herdr/install_test.go`
- `internal/herdr/install_internal_test.go`
- `.gitignore`
- `docs/guides/herdr.md`
- `changes/herdr-panel/design.md`
- `changes/herdr-panel/closeout.md`
- `changes/herdr-panel/handoffs/phase-9.md` (new)
