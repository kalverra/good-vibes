# Phase 2: Phase 2: Wire turn activation, deactivation, and blocked retention

## Done

### Task 3: Wire `coreHost.hide` in `internal/runner/runner.go` and `internal/runner/core.go` so…

- `coreHost` now has `hide(ctx, role)`, and `roleAdapter` calls it through a new `hideHost` interface.
- `roleAdapter.finish` and `Answered` hide the role's pane when the turn settles without `statusBlocked`; a blocked turn keeps its pane open for a person.
- `roleAdapter.resume` hides after a clean resumed turn too, which covers a dialog hold that clears and settles.
- `Start` calls the new `runner.closeWall(ctx)` on a clean completion, closing any pane still open. A stop or blocker leaves panes in place.
- Tests cover clean-turn close, blocked retention until `Answered`, warm-spare adoption, replacement and resume turns, retire, and `closeWall`.

### Task 4: Update `docs/guides/herdr.md` to document dynamic open-on-active / close-on-inactive…

- `docs/guides/herdr.md` now describes the zero-slot wall, a pane opening when an agent's turn starts, closing when the turn settles cleanly, staying open for a blocked turn, and a clean finish closing any pane left open.
- The guide explains the first split on the run pane's explicit ID, concurrent agents stacking below with a cap of 6, focus snapshot and restore, warm-spare swaps, stop and resume behavior, and the 6-pane overflow staying hidden.
- The stale steady-grid, slot-count, placeholder, dead-slot repair, and recorded-tab-reuse descriptions are gone, along with the corresponding wording in the panel, find-the-agents, and layout sections.
- `docs/reference/commands.md` and `docs/reference/config.md` no longer call the desktop app's panes placeholder slots.
- `good-vibes verify docs` passes with only the three pre-existing warnings, and `good-vibes verify markdown` is clean.

## Deviations

### Task 3

- The design names only `finish` and `Answered` for hiding. A resumed turn that settles cleanly also closes its pane, so a cleared dialog hold does not leave a stale pane behind.
- `Grid.Close` runs from `Start`'s success path rather than the `finish` method, so the resync completion path and the normal completion path both close panes.

### Task 4

- The task names only `docs/guides/herdr.md`, but `docs/reference/commands.md` and `docs/reference/config.md` each carried a sentence that the dynamic panes made false. Both now say a pane opens in the run terminal's own tab while a turn runs.

## Open issues

### Task 3

- A test with a shared grid now sees one open/close pair per turn. Tests that used to assert a pane stayed open after `Run` assert the closed pane and the hidden live agent instead.

### Task 4

- The design's manual desktop Herdr pass has not been run here. A person should still watch one change through work, verify, review, fix, and approve to confirm the live app closes panes on clean turns and keeps a blocked agent's pane open.
- `docs/decisions/herdr/herdr-agent-grid.md` still describes the old steady-grid design. It is the historical ADR for that decision, so it was left unchanged.

## Next-phase notes

### Task 3

- Task 4 updates `docs/guides/herdr.md`; it still describes the placeholder-slot wall.

### Task 4

- None. This was the last task in the phase.

## Files touched

- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/orchestrate/run.go`
- `internal/orchestrate/wall.go`
- `internal/orchestrate/wall_test.go`
- `internal/runner/core.go`
- `internal/runner/core_test.go`
- `internal/runner/grid_test.go`
- `internal/runner/runner.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: gv-fix 1.7s, markdown reused, docs reused; skipped: lint (no matching files), test (no matching files), test-runs (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
