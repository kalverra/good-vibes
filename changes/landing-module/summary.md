---
slug: landing-module
run: 20261130-214626-landing-module
outcome: done
generated: 2026-11-30T22:45:22Z
---

# Run summary: landing-module

## Outcome

- Status: done
- Branch: landing-module
- Close-out: written
- Close: pending
- Final verdict: claude@claude-opus-5-5 approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 3
- Checkpoints: 8
- Duration: 55m47s
- Cost: $2.01
- Fresh input tokens: 1058308
- Cache read tokens: 39802134
- Cache write tokens: 128216
- Output tokens: 285609

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-opus-5-5 | 1639513 | $1.13 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 39634754 | $0.88 |

## Phases

### Phase 1: Move the screen model and recovery rules into ship

Tasks:

- [x] Add `internal/ship` with the screen model moved from `internal/tui/land.go` (`Action`, `File`, `Problem`, `Preflight`, `ScreenOptions`, `PRResult`, `ScreenResult`); `tui.Land` takes and returns them, and `App.Land`, `land.go`, and the tui and cli tests use them. Add `internal/ship` to `orchestrated-runs` `covers`.
- [x] Move `blocked`, `switchBlockers`, `preflightView`, the conflict problem, `dirtyTreeError`, and `mergeConflictError` into ship as pure functions with table tests over literal `gitx.LandPreflight` values; the cli session calls them.

Phase totals: 2 checkpoints, 12m23s, $0.13, 5637316 input / 44492 output / 5479318 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `internal/ship` with the screen model moved from `internal/tui/land.go` (`Action`, `File`, `Problem`, `Preflight`, `ScreenOptions`, `PRResult`, `ScreenResult`); `tui.Land` takes and returns them, and `App.Land`, `land.go`, and the tui and cli tests use them. Add `internal/ship` to `orchestrated-runs` `covers`.

- Added `internal/ship/screen.go` with `Action`, `File`, `Problem`, `Preflight`, `ScreenOptions`, `PRResult`, and
  `ScreenResult`, plus the action constants (`Merge`, `Switch`, `Keep`, `Overwrite`, `Stash`, `Recheck`, `Sign`,
  `OpenPR`).
- `tui.Land` now takes `ship.ScreenOptions` and returns `ship.ScreenResult`. The screen keeps only the unexported
  `landBack` action for its signing view.
- `App.Land`, `internal/cli/land.go`, and the tui and cli tests now use the ship types.
- Added `internal/ship` to the `covers` list in `docs/concepts/orchestrated-runs.md`.
- Gate fix: removed the unreachable nil check in `internal/orchestrate/turn.go` because `stopBlocked` always returns an
  error, dropped the constant question argument from the `writeBlockRequest` test helper, and let `rumdl` reflow
  `docs/decisions/role-turn.md`.

### Task 2: Move `blocked`, `switchBlockers`, `preflightView`, the conflict problem, `dirtyTreeError`, and `mergeConflictError` into ship as pure functions with table tests over literal `gitx.LandPreflight` values; the cli session calls them.

- Added `internal/ship/recovery.go` with pure functions over `gitx.LandPreflight`: `Blocked`, `SwitchBlockers`,
  `PreflightView`, `ConflictProblem`, and `DirtyTreeError`, plus the exported `MergeConflictError` and a `Decisions`
  value for the recovery choices made so far.
- The cli session now calls those functions. It keeps the git inspection and `preflightFor` calls, but no longer owns
  the recovery rules, and `mergeConflictError`/`dirtyTreeError`/`conflictFiles` are gone from `internal/cli/land.go`.
- Added `internal/ship/recovery_test.go` with table tests built from literal `gitx.LandPreflight` values for each
  function, covering every `CanOverwrite`, `CanStash`, and switch-blocker case.

### Phase 2: Ship and land through one module

Tasks:

- [x] Move `landSession` into ship as `session` with `decisions` and `result`; add the `Repo`, `Screen`, and `Forge` ports, `NewGitRepo`, and `ship.Land`; `commit --merge` and `--checkout` call `ship.Land` with a tui screen adapter and a cli forge adapter and render its `Outcome`. Existing cli land tests pass unchanged in what they assert.
- [x] Add `ship.Ship` and `ship.Replay` with the `Resync` port and `result.shipState`; `implement` and `pr` call them, and `ship`, `shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, and `replayForLanding` leave cli. Delete the `askLand` line prompt, `AskLandForTest`, and `ShipRecipeForTest`; `ship_resync_test` and the land tests pass.
- [x] Amend `ARCHITECTURE.md` "Entry and flow": add `ship` (Ship recipe, landing recovery, ship state) below `cli`, show `tui` rendering ship's screen model, and say in the prose that `cli` holds no landing state.

Phase totals: 3 checkpoints, 21m1s, $0.36, 13424998 input / 117776 output / 12961008 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, task-5 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 3: Test the recipe on fakes

Tasks:

- [x] Add `fakeRepo`, `fakeScreen`, and `fakeForge` in ship tests and the recipe, outcome, and `Land` scenarios from Verification; add the `GitRepo` real-git tests for backup, stash, fast-forward refusal, conflict abort, and prune.
- [x] Cut `land_test.go` to cli wiring (implement with the `App.Land` hook, `commit --merge` with and without a screen, `pr` replay, auto-closed landing output); delete `ShipScreenForTest` and `ShipWithPublishForTest`; list in the handoff which test replaces each deleted one.

Phase totals: 3 checkpoints, 21m28s, $1.49, 21373782 input / 117257 output / 20853738 cache read / 128216 cache write tokens

Checkpoints: task-6, task-7, final Review fixes: 0 Integration checks: 0

#### Done

### Task 6: Add `fakeRepo`, `fakeScreen`, and `fakeForge` in ship tests and the recipe, outcome, and `Land` scenarios from Verification; add the `GitRepo` real-git tests for backup, stash, fast-forward refusal, conflict abort, and prune.

- Filled the remaining fake-backed recipe scenarios: a diverged base and a main checkout on the wrong branch both open
  the screen at the merge step and never write a merge commit.
- Added the manual `Land` scenario where a stale change copy opens the screen, the person accepts overwrite, and the
  merge lands without stashing.
- Added `GitRepo` real-git tests for backing up and restoring a tracked file, stashing and unstashing an overlapping
  edit, fast-forwarding an ahead branch, refusing a diverged base, aborting a conflicted merge cleanly, and pruning an
  auto-closed change folder.
- Added a hermetic `TestMain` to `internal/ship` so the real-git tests share gitx's fixed identity and ignored global
  config.

### Task 7: Cut `land_test.go` to cli wiring (implement with the `App.Land` hook, `commit --merge` with and without a screen, `pr` replay, auto-closed landing output); delete `ShipScreenForTest` and `ShipWithPublishForTest`; list in the handoff which test replaces each deleted one.

- Cut `internal/cli/land_test.go` from 1,587 to 385 lines. It now covers only cli wiring: implement through `App.Land`
  and its report, `commit --merge` with and without a screen (including `--sign`), `pr` replay before publishing, and
  the auto-closed landing output.
- Deleted `ShipScreenForTest` and `ShipWithPublishForTest` from `export_test.go`; `ShipForTest` is the only ship helper
  left.
- Added the ship fake cases the deleted cli tests needed: ask with no screen, a forge error, a failed stash pop,
  conflict keep, conflict switch, sign/grouping callbacks, and a no-screen manual merge.
- Extended `TestShipMergesThenPushesAndSavesState` with checkpoints, a seeded summary, and the "configured mode keeps
  the screen closed" assertion.
- Moved `shipTestConfig` to `ship_resync_test.go` and moved the base-branch refusal test to `publish_test.go`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/guides/herdr.md — still true: it covers the panel, run wall, and `good-vibes commit <slug>` landing, and none of that changed; the tui landing screen keeps its layout and keys. (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: `commit --merge|--checkout`, the landing screen keys, the recipe fallback, and the no-terminal refusal behave and print as before, and the doc never described the removed line prompt. (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the turn.go edit only removes a branch that could not run, because `stopBlocked` always returns the stop error; the blocker and pending fields and the resync fallback are unchanged. (claude@claude-opus-5-5)
