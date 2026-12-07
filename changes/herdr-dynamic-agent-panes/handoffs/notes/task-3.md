# Task 3: Close agent panes when a turn settles

## Done

- `coreHost` now has `hide(ctx, role)`, and `roleAdapter` calls it through a new `hideHost` interface.
- `roleAdapter.finish` and `Answered` hide the role's pane when the turn settles without `statusBlocked`; a blocked turn keeps its pane open for a person.
- `roleAdapter.resume` hides after a clean resumed turn too, which covers a dialog hold that clears and settles.
- `Start` calls the new `runner.closeWall(ctx)` on a clean completion, closing any pane still open. A stop or blocker leaves panes in place.
- Tests cover clean-turn close, blocked retention until `Answered`, warm-spare adoption, replacement and resume turns, retire, and `closeWall`.

## Deviations

- The design names only `finish` and `Answered` for hiding. A resumed turn that settles cleanly also closes its pane, so a cleared dialog hold does not leave a stale pane behind.
- `Grid.Close` runs from `Start`'s success path rather than the `finish` method, so the resync completion path and the normal completion path both close panes.

## Open issues

- A test with a shared grid now sees one open/close pair per turn. Tests that used to assert a pane stayed open after `Run` assert the closed pane and the hidden live agent instead.

## Next-phase notes

- Task 4 updates `docs/guides/herdr.md`; it still describes the placeholder-slot wall.

## Commit

feat(runner): Close agent panes after clean turns

Panes stayed open after a turn ended, so the run tab carried stale agent views. Detaching the agent and closing only the placeholder keeps the conversation alive as a hidden sub-agent while the tab returns to the dashboard.
