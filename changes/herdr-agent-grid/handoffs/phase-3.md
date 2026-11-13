# Phase 3: Phase 3: Docs

## Done

### Task 6: Docs: rewrite the wall paragraphs and the "Layout and logs" section of `docs/guides/herdr.md`, and fix its statements that the app uses plain output and that the watch pane draws the run. Update the runners section of `docs/concepts/orchestrated-runs.md`, the `wall` shape and the `watch` text in `docs/reference/commands.md`, and the plain-output sentence in `docs/reference/config.md`. Refresh `sources` and `last_verified` front matter, then run `good-vibes docs lint` and `good-vibes docs index`.

- Rewrote the wall paragraphs, warm-spare pane note, agent-finding text, worktree-spaces references, and "Layout and logs" section in `docs/guides/herdr.md` to describe the steady slot grid, placeholder terminals, slot release/reuse, and default dashboard output in the desktop app.
- Updated the `Runners` section of `docs/concepts/orchestrated-runs.md` to remove the stale plain-output and pointer-line statements and document the wall slot grid.
- Updated `docs/reference/commands.md` (`version: 7`, `wall` shape without `terminal`, `watch` text without the watch-pane reference, and `internal/feed/*.go` in `sources`).
- Removed the stale plain-output sentence from `docs/reference/config.md`.
- Ran `good-vibes docs lint` and `good-vibes docs index` (`docs/llms.txt` updated).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`

## Run log

- Mode: 
- Checkpoints: task-6
- Verify: verify passed: docs 600ms; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
