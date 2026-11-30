# Task 3 handoff

## Done

- Moved `landSession` into `internal/ship` as the private `session`, splitting its state into `decisions` and `result`
  and driving it through the new `Repo`, `Screen`, and `Forge` ports. `NewGitRepo` binds the branch, change prefix,
  change copy, close state, backup, and replay work the ports used to reach for.
- Added `ship.Land` for `commit --merge` and `commit --checkout`. It opens the screen when one is available, errors with
  `DirtyTreeError` or `MergeConflictError` when nobody can be asked, and returns an `Outcome`.
- Added a `tui` screen adapter and a cli forge adapter in `cli`, and moved the follow-up rendering (recipe commands,
  land-later pair, close step, PR hint) into cli over the outcome.
- `internal/cli/land.go` dropped its landing session, git backup/move helpers, merge/checkout plumbing, and stash pop
  code. The existing land tests pass without changing what they assert.

## Deviations

- `ship.RunRecipe` is a temporary exported entry alongside `Land`. cli still owns the base resync, the landing replay,
  and `recordShip`, so its recipe driver needs the session for one more phase. The next task should fold it into
  `ship.Ship` and delete it.
- `Outcome` carries the raw result fields (`MergedHead`, `MergedBranch`, `CheckedOut`, `Pushed`, `RanSteps`) instead of
  the design's `State`. `recordShip` stays in cli until `result.shipState` moves, so it reads those fields. The next
  task should replace them with `State`.
- `ship.Land` accepts mode `""` so cli's ask path can open the ready view through it. The design's no-screen split still
  holds: mode `""` with no screen keeps the branch, while a manual mode with no screen returns the dirty-tree or
  conflict error.

## Open issues

- `askLand`, `AskLandForTest`, `ShipRecipeForTest`, `ShipScreenForTest`, and `ShipWithPublishForTest` are still in cli,
  as the next task requires.
- `problemFromPreflight` in `internal/tui/land.go` still rebuilds a `ship.Problem` from a `ship.Preflight`; unchanged
  from the previous phase.
- `Ship`,`shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, and `replayForLanding` remain in cli. `shipRecipe`
  builds the signed flag and passes the policy recipe to `ship.RunRecipe`; `recordShip` builds `ShipState` from the
  outcome.

## Next-phase notes

- Add `ship.Ship` around `ship.RunRecipe`: resync through a `Resync` port, then replay, then the recipe, then save the
  state built by `result.shipState(policy, commits, now)`. Delete `RunRecipe` and the raw `Outcome` fields when `State`
  replaces them.
- `Options` already carries `Dir`, `Config`, `Repo`, `Screen`, `Forge`, `Now`, `Out`, and `Err`; add `Resync` there.
- `ship.Land` sets `manual`, which is what makes a no-screen dirty tree or conflict an error instead of a `Next` list.
  Keep that distinction when `Ship` moves.
- The `cliScreen` adapter injects stdin and stdout in `openLand`, so `tui.Land` keeps its streams while `ship` never
  imports `tui`.

## Commit

Move landing into ship and land from commit

Landing decisions and git side effects belong in one module, not in the command package. `commit --merge` and
`--checkout` now call `ship.Land` through small screen and forge adapters, which lets the recipe follow in the next
task without a second landing implementation.
