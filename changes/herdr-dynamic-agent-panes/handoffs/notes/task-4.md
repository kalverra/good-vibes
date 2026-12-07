# Task 4: Document dynamic agent panes

## Done

- `docs/guides/herdr.md` now describes the zero-slot wall, a pane opening when an agent's turn starts, closing when the turn settles cleanly, staying open for a blocked turn, and a clean finish closing any pane left open.
- The guide explains the first split on the run pane's explicit ID, concurrent agents stacking below with a cap of 6, focus snapshot and restore, warm-spare swaps, stop and resume behavior, and the 6-pane overflow staying hidden.
- The stale steady-grid, slot-count, placeholder, dead-slot repair, and recorded-tab-reuse descriptions are gone, along with the corresponding wording in the panel, find-the-agents, and layout sections.
- `docs/reference/commands.md` and `docs/reference/config.md` no longer call the desktop app's panes placeholder slots.
- `good-vibes verify docs` passes with only the three pre-existing warnings, and `good-vibes verify markdown` is clean.

## Deviations

- The task names only `docs/guides/herdr.md`, but `docs/reference/commands.md` and `docs/reference/config.md` each carried a sentence that the dynamic panes made false. Both now say a pane opens in the run terminal's own tab while a turn runs.

## Open issues

- The design's manual desktop Herdr pass has not been run here. A person should still watch one change through work, verify, review, fix, and approve to confirm the live app closes panes on clean turns and keeps a blocked agent's pane open.
- `docs/decisions/herdr/herdr-agent-grid.md` still describes the old steady-grid design. It is the historical ADR for that decision, so it was left unchanged.

## Next-phase notes

- None. This was the last task in the phase.

## Commit

docs(herdr): Describe dynamic agent panes

The guide still described a fixed grid of placeholder slots held open for the whole run. Agents now open a pane when their turn starts and close it when the turn settles, so the guide now matches the panes people actually see and how a blocked agent keeps its pane.
