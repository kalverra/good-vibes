# Phase 2: Phase 2: Ship and land through one module

## Done

### Task 3: Move `landSession` into ship as `session` with `decisions` and `result`; add the `Repo`, `Screen`, and `Forge` ports, `NewGitRepo`, and `ship.Land`; `commit --merge` and `--checkout` call `ship.Land` with a tui screen adapter and a cli forge adapter and render its `Outcome`. Existing cli land tests pass unchanged in what they assert.

- Moved `landSession` into `internal/ship` as the private `session`, splitting its state into `decisions` and `result`
  and driving it through the new `Repo`, `Screen`, and `Forge` ports. `NewGitRepo` binds the branch, change prefix,
  change copy, close state, backup, and replay work the ports used to reach for.
- Added `ship.Land` for `commit --merge` and `commit --checkout`. It opens the screen when one is available, errors with
  `DirtyTreeError` or `MergeConflictError` when nobody can be asked, and returns an `Outcome`.
- Added a `tui` screen adapter and a cli forge adapter in `cli`, and moved the follow-up rendering (recipe commands,
  land-later pair, close step, PR hint) into cli over the outcome.
- `internal/cli/land.go` dropped its landing session, git backup/move helpers, merge/checkout plumbing, and stash pop
  code. The existing land tests pass without changing what they assert.

### Task 4: Add `ship.Ship` and `ship.Replay` with the `Resync` port and `result.shipState`; `implement` and `pr` call them, and `ship`, `shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, and `replayForLanding` leave cli. Delete the `askLand` line prompt, `AskLandForTest`, and `ShipRecipeForTest`; `ship_resync_test` and the land tests pass.

- Added `ship.Ship`, which syncs through the new `Resync` port (retrying once), falls back to the screen when the base
  keeps moving, replays the branch, runs the policy recipe, and saves `run.Ship` plus the run summary.
- Added `ship.Replay` for `pr` and aligned `Outcome` with the design shape: `State` from `Ship`, with only the fields
  cli renders for either entry.
- Replaced `recordShip`'s field copying with `result.shipState(policy, commits, now)`; `Ship` now owns saving the state.
- Deleted cli's `ship`, `shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, `replayForLanding`, and the `askLand`
  line prompt. `implement` calls `ship.Ship`, `pr` calls `ship.Replay`, and `commit --merge`/`--checkout` still call
  `ship.Land`.
- Deleted `AskLandForTest` and `ShipRecipeForTest`. The moved-base test now calls `ship.Ship` directly with `Resync`
  nil. Added fake-backed ship tests for the recipe, resync fallback, replay, and no-screen land paths.

### Task 5: Amend `ARCHITECTURE.md` "Entry and flow": add `ship` (Ship recipe, landing recovery, ship state) below `cli`, show `tui` rendering ship's screen model, and say in the prose that `cli` holds no landing state.

- Added `ship` to the "Entry and flow" diagram with its three jobs: the Ship recipe, landing recovery, and ship state.
- Showed `tui` feeding the landing screen into `ship`, since `tui` renders the model `ship` defines.
- Prose now says `ship` owns the recipe and landing, and that `cli` holds no landing state: it builds adapters and
  renders the outcome.

## Deviations

### Task 3

- `ship.RunRecipe` is a temporary exported entry alongside `Land`. cli still owns the base resync, the landing replay,
  and `recordShip`, so its recipe driver needs the session for one more phase. The next task should fold it into
  `ship.Ship` and delete it.
- `Outcome` carries the raw result fields (`MergedHead`, `MergedBranch`, `CheckedOut`, `Pushed`, `RanSteps`) instead of
  the design's `State`. `recordShip` stays in cli until `result.shipState` moves, so it reads those fields. The next
  task should replace them with `State`.
- `ship.Land` accepts mode `""` so cli's ask path can open the ready view through it. The design's no-screen split still
  holds: mode `""` with no screen keeps the branch, while a manual mode with no screen returns the dirty-tree or
  conflict error.

### Task 4

- `ShipScreenForTest` and `ShipWithPublishForTest` stay in cli. The task named only `ShipRecipeForTest` and
  `AskLandForTest` for deletion, and the screen and publish wiring tests still use them. The design's `Removed` section
  lists all three; treat the last two as Phase 3 work with the cli land tests.

## Open issues

### Task 3

- `askLand`, `AskLandForTest`, `ShipRecipeForTest`, `ShipScreenForTest`, and `ShipWithPublishForTest` are still in cli,
  as the next task requires.
- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight`; unchanged
  from the previous phase.
- `Ship`,`shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, and `replayForLanding` remain in cli. `shipRecipe`
  builds the signed flag and passes the policy recipe to `ship.RunRecipe`; `recordShip` builds `ShipState` from the
  outcome.

### Task 4

- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight` after a
  recheck. Unchanged from the previous phase.
- `MergeConflictError` still exposes its fields for the cli adapter; keep them in sync with the conflict problem.
- `ShipScreenForTest` and `ShipWithPublishForTest` remain as described under Deviations.

### Task 5

- The "Git and worktree safety" diagram still labels the path into the main checkout as `commit --merge or
  --checkout`, which is accurate, but it does not name `ship`. No task asked for it.

## Next-phase notes

### Task 3

- Add `ship.Ship` around `ship.RunRecipe`: resync through a `Resync` port, then replay, then the recipe, then save the
  state built by `result.shipState(policy, commits, now)`. Delete `RunRecipe` and the raw `Outcome` fields when `State`
  replaces them.
- `Options` already carries `Dir`, `Config`, `Repo`, `Screen`, `Forge`, `Now`, `Out`, and `Err`; add `Resync` there.
- `ship.Land` sets `manual`, which is what makes a no-screen dirty tree or conflict an error instead of a `Next` list.
  Keep that distinction when `Ship` moves.
- The `cliScreen` adapter injects stdin and stdout in `openLand`, so `tui.Land` keeps its streams while `ship` never
  imports `tui`.

### Task 4

- Phase 3 deletes the cli land tests and the remaining screen and publish test helpers. Map each deleted case to the
  ship fake tests in `internal/ship/ship_test.go` or the real-git adapter tests the design asks for.
- `Ship` saves state even when a screen or preflight error ends the recipe, matching the old cli behavior; a resync or
  replay failure returns before saving. `Replay` is a no-op for stopped runs, real-commit runs, and missing worktrees.
- The `Resync` port is one `orchestrate.Resync` call; `Ship` owns the two-attempt retry. A test that needs a settled
  base can pass `Resync: nil`.
- cli still derives `signed` for recipe commands from `outcome.State.Signed`, falling back to the config for `Land`.

### Task 5

- Phase 3 deletes the cli land tests and the remaining `ShipScreenForTest` and `ShipWithPublishForTest` helpers. The
  architecture map is already updated for the end state.

## Files touched

- `ARCHITECTURE.md`
- `internal/cli/commit.go`
- `internal/cli/export_test.go`
- `internal/cli/implement.go`
- `internal/cli/land.go`
- `internal/cli/land_test.go`
- `internal/cli/publish.go`
- `internal/ship/ports.go`
- `internal/ship/session.go`
- `internal/ship/ship_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: markdown 200ms; skipped: lint (no matching files), test (no matching files), mod (no matching files), tidy (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
