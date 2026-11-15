# Task 2 handoff

## Done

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

## Deviations

- The design says the snapshot happens before `terminal.show`. It actually runs before slot claim/growth/repair as well,
  so a failed snapshot leaves the wall topology untouched instead of only skipping the show. This keeps one rule — no
  snapshot, no app mutation — and matches the verification requirement that a failed snapshot means no show.

## Open issues

- The focus tests use a fake `herdr-app`. Real-app behavior (including a fast manual switch during the swap) still needs
  the real Herdr pass in the design's verification section. If flicker remains, request a non-focusing `terminal.show`
  rather than adding polling or delays.
- A partial `herdr-app status` reply restores only the fields it reports; an empty field is not guessed. That keeps a
  partial reply from selecting an unrelated space or pane.
- The dashboard still reserves rows for an empty Live Inspector on hosted runs; the status-only composition is phase 2.

## Next-phase notes

- Every placement path already goes through `Grid.Show`, so no other call site needs snapshot logic. Do not add a second
  snapshot around `coreHost.place`.
- `wallFakeApp.statusState` defaults to empty fields, which makes old tests issue no restore calls. Set it when a test
  needs to exercise focus restoration.
- Focus restore helpers live on `appClient` (`status`, `snapshot`, `restoreFocus`); `focusSnapshot` and `appStatus` are
  convertible, so adding a status field means updating both types together.
