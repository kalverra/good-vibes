# Design: Move the Ship recipe and landing out of cli

## Context

- **Where the flow lives.** `internal/cli/land.go` (1,433 lines) holds all of it:
  - `ship` (line 278) runs the resync retry, the landing replay, the recipe, then `recordShip`.
  - `shipRecipe` (305) picks keep, ask, or a step list; `askShip` (434) opens the screen or falls back.
  - `landSession` (518–555) carries about 20 mutable fields: `mode`, `recipe`, `ffOnly`, `interactive`, `preselect`, the
    decisions `pending`, `overwriteStale`, `stashConflicts`, `stashed`, and the outcome `landed`, `signed`, `prOpened`,
    `mergedHead`, `mergedBranch`, `checkedOut`, `pushed`, `kept`, `ranSteps`.
  - `runRecipe`, `performStep`, `blockAt` (559–632) run steps and resume after the screen.
  - `recordShip` (352–397) builds `orchestrate.ShipState` field by field, saves the run, and refreshes the summary.
  - `blocked`, `switchBlockers`, `preflightView` (956–1070) turn a `gitx.LandPreflight` into `tui.LandProblem` and
    `tui.LandPreflight`.
- **Callers.** `implement.go:828` calls `c.ship` after the dashboard closes. `commit.go:144–147` calls
  `applyLandInteractive` (screen) or `land` (no screen) for `--merge` and `--checkout`. `publish.go:100` calls
  `replayForLanding` before `pr` publishes a finished run.
- **Run reads.** The file reads 13 run fields in 74 places (`Branch` 22, `Slug` 18, `PR` 7, `Close` 7, `Status` 4, `ID`
  4, and seven others). `ship`, `recordShip`, `resyncForShip`, and `replayForLanding` each check
  `run.Status != orchestrate.Done`.
- **Import graph.** `tui` imports `orchestrate`; `orchestrate` imports `publish`, `closing`, and `gitx`, never `tui` or
  `cli`. So the screen's model cannot live in `orchestrate` while `tui` renders it, and a module that both owns the
  model and calls `orchestrate` must sit between them.
- **Screen model.** `internal/tui/land.go` defines `LandAction`, `LandFile`, `LandProblem`, `LandPreflight`,
  `LandOptions` (with `Apply`, `Recheck`, `Cycle`, `Sign`, `OpenPR`, `OpenBranchPR` callbacks), `LandPRResult`, and
  `LandResult`. Only `cli` uses them outside `tui`. `App.Land` injects a fake screen in tests (`cli_test.go:103`).
- **Dead line prompt.** `askShip` falls back to `askLand` (`[m]erge / [c]heckout / [l]ater`) when `interactive` is true
  but `canLandScreen` is false. Every production caller sets `interactive` from
  `isTerminalReader(stdin) && isTerminal(stdout)`, the same checks `canLandScreen` makes, so only `ShipForTest` with a
  string reader reaches it.
- **Tests.** `land_test.go` is 1,604 lines with 56 `gitIn`, 35 `newHarness`, and 18 `checkpointedRun` calls.
  `export_test.go` has `ShipForTest`, `ShipRecipeForTest` (skips resync and replay), `ShipScreenForTest`,
  `ShipWithPublishForTest`, and `AskLandForTest`.
- **Glossary.** **Landing** means merging a group lane into the run tree. This module lands a run into the main
  checkout, so it takes the name of the **Ship recipe** instead.

```mermaid
flowchart TD
  IMPL[cli implement] --> SHIP[cli ship]
  SHIP --> RES[resyncForShip -> orchestrate.Resync]
  SHIP --> REP[replayForLanding -> Store.Materialize]
  SHIP --> REC[shipRecipe / askShip]
  REC --> SESS[landSession: 20 fields]
  COMMIT[cli commit --merge] --> SESS
  COMMIT --> LAND[cli land: no screen]
  SESS --> GITX[gitx.Repo]
  SESS --> TUI[tui.Land + tui.Land* types]
  SESS --> PUBC[cli publishSingleRun / publishCurrentBranch]
  SHIP --> RECORD[recordShip -> Save + RefreshRunSummary]
  PR[cli pr] --> REP
```

## Approach

### Package and layering

New package `internal/ship`. It imports `orchestrate`, `gitx`, `config`, and `closing`. `tui` imports `ship` for the
screen model; `ship` never imports `tui` or `cli`. `cli` builds adapters and renders the outcome.

```mermaid
flowchart TD
  CLI[cli: terminal checks, adapters, render outcome] --> SHIP[ship: Ship, Land, Replay]
  CLI --> TUI[tui.Land]
  TUI --> SHIPM[ship: screen model types]
  SHIP --> ORCH[orchestrate: policy, store, resync, commit plans]
  SHIP --> GITX[gitx]
  SHIP --> CLOSING[closing]
  TUI --> ORCH
```

### Interface

Three entries, one per caller. Each checks `Done` once.

```go
type Options struct {
    Dir    string
    Config config.Config // fallback; Ship reads orchestrate.PolicyFor(run, cfg)
    Repo   Repo          // required
    Screen Screen        // nil: nobody to ask
    Forge  Forge         // nil: no PR actions
    Resync Resync        // nil: skip the base resync
    Now    func() time.Time
    Out, Err io.Writer   // progress lines and warnings
}

// Ship finishes a done run with its recipe and saves run.Ship.
func Ship(ctx context.Context, run *orchestrate.Run, o Options) (Outcome, error)
// Land lands a run by hand (commit --merge / --checkout), through the screen when o.Screen is set.
func Land(ctx context.Context, run *orchestrate.Run, mode string, signed bool, o Options) (Outcome, error)
// Replay writes a done checkpoint run's branch before it lands or publishes.
func Replay(run *orchestrate.Run, o Options) error

type Outcome struct {
    State    *orchestrate.ShipState // set by Ship, nil from Land
    Landed   bool
    Merged   bool     // the landing was a merge
    PROpened bool
    PRHint   bool     // print the "pr --current" follow-up
    Kept     bool
    Next     []string // recipe steps still to run; empty with Kept means "land later"
}
```

`cli` keeps what is about the terminal: it sets `Screen` only when both streams are terminals or `App.Land` is set, it
sets `Forge` only when `publish.provider` is set or `App.PublishProvider` is injected, and it renders `Outcome`: recipe
commands for `Next`, the land-later pair for `Kept`, `closing.NextStep` and `cleanupRun` after a landing, and the PR
hint. `PRHint` keeps today's split: the no-screen `Land` path prints the hint after any merge, the screen and recipe
paths only when a forge exists.

### Ports

Each port has a fake the new tests use, and Screen also has two real adapters. The clock and writers are values.

```mermaid
classDiagram
  class Repo {
    <<port>>
    Inspect(mode) LandPreflight
    Stash(msg, paths)
    Unstash()
    BackUp(blockers) dir
    Merge(branch) conflicts
    FastForward(branch) bool
    Switch(branch)
    Head() string
    CurrentBranch() string
    Push(remote, branch)
    Replay(MaterializeOptions) Materialized
  }
  class Screen {
    <<port>>
    Open(ctx, ScreenOptions) ScreenResult
  }
  class Forge {
    <<port>>
    RunPRLabel(current) string
    BranchPRLabel(current) string
    OpenRunPR(ctx) PRResult
    OpenBranchPR(ctx, branch) PRResult
  }
  class Resync {
    <<func port>>
    (ctx, run) next, moved, err
  }
  Repo <|.. GitRepo : ship, gitx + Store.Materialize
  Repo <|.. fakeRepo : ship tests
  Screen <|.. tuiScreen : cli, tui.Land
  Screen <|.. appLandHook : cli tests
  Screen <|.. fakeScreen : ship tests
  Forge <|.. cliForge : cli, publishSingleRun / publishCurrentBranch
  Forge <|.. fakeForge : ship tests
```

- **Repo** is the main checkout for one run. `NewGitRepo(dir, run)` binds the branch, change prefix, change copy, and
  close state that `InspectLanding` needs, so the port speaks in landing modes, not run fields. `BackUp` moves files
  into `.good-vibes/runs/<id>/main-backup/`, restores tracked ones, and prunes an auto-closed change folder; `moveFile`
  and `pruneEmptyDirs` move with it. `Replay` wraps `orchestrate.Store.Materialize`, which already saves `CommitPer` and
  `BranchHead`. The in-memory fake scripts each answer (preflight per mode, conflict paths, fast-forward refusal, push
  error) and records calls.
- **Screen** takes `ship.ScreenOptions` (today's `tui.LandOptions`). The session fills the callbacks as today.
- **Forge** wraps cli's publish flow and the label lookup (`prLabel`, `branchPRLabel`) that calls
  `publish.ResolveBaseLocal`. That flow stays in cli; the port only asks it to run.
- **Resync** is a closure over `orchestrate.Resync` with the harness registry and environment. It replaces
  `ShipRecipeForTest`, which existed only to skip the resync.

### Session

The private `session` keeps today's logic. It loses `c`, `dir`, `cfg`, and `interactive` (now `Screen != nil`), and
groups the rest into two values so the outcome has one builder:

- `decisions`: `pending`, `overwriteStale`, `stashConflicts`, `stashed`, `preselect`.
- `result`: `landed`, `signed`, `prOpened`, `mergedHead`, `mergedBranch`, `checkedOut`, `pushed`, `kept`, `ranSteps`.

`result.shipState(policy, commits, now)` replaces `recordShip`'s field copying, keeping its rules: `Steps` is the ran
steps or the policy's recipe, `Kept` is `kept || (!landed && !prOpened)`, `Commits` counts plans at the current
grouping, and `At` is RFC 3339 UTC.

### Recipe flow

```mermaid
stateDiagram-v2
  [*] --> Resync: Ship on a done run
  Resync --> Ask: base moved twice
  Resync --> Replay: synced or unchanged
  Replay --> Keep: empty recipe
  Replay --> Ask: recipe is [ask]
  Replay --> Step: recipe steps
  Step --> Step: step ok, next
  Step --> Blocked: problem or error
  Blocked --> Next: no Screen or step is push
  Blocked --> Screen: open at step, preselected
  Screen --> Step: action finished the step, rest continue
  Screen --> Next: keep or other action
  Step --> Record: all steps ran
  Ask --> Record
  Keep --> Record
  Next --> Record: Next = remaining steps
  Record --> [*]: save run, refresh summary
```

### Recovery rules

`blocked`, `switchBlockers`, `preflightView`, the merge-conflict problem, `dirtyTreeError`, and `mergeConflictError`
become pure functions in ship over `gitx.LandPreflight` and the session's decisions. `Land` with no screen turns a
blocking problem into `dirtyTreeError` and a conflict into `mergeConflictError`, so `commit --merge` without a terminal
prints the same text and never moves or stashes a person's edits.

```mermaid
flowchart LR
  PF[gitx.LandPreflight] --> B{stale change<br/>and not overwrite?}
  B -->|yes| OW[problem: CanOverwrite]
  PF --> D{dirty conflicts<br/>and not stash?}
  D -->|yes| ST[problem: CanStash]
  PF --> SW[switch blockers:<br/>checkout preflight minus merge preflight]
  OW & ST --> SCREEN[screen, or dirtyTreeError without one]
```

### Removed

- The `askLand` line prompt and `AskLandForTest`. No production path reaches it; "no screen" keeps the branch and prints
  the commands.
- `ShipRecipeForTest`, `ShipScreenForTest`, `ShipWithPublishForTest`. Recipe tests call `ship.Ship` with fakes; cli
  keeps `ShipForTest` for wiring.

### Rejected

- **Put it in orchestrate.** `tui` imports `orchestrate`, so the screen model would have to stay in `tui` and ship would
  translate to it, or orchestrate would own a view model. Both are worse than a small module both can import.
- **Translate a ship model to tui types in cli.** A second copy of seven types with a field-by-field mapper is a shallow
  layer with no behavior.
- **No Repo port, temp repos only.** Keeps 109 setup calls for tests about step order. The fake is used by most of the
  new tests, so the seam is real.
- **A Clock port.** `Now func() time.Time` is enough; no behavior hides behind it.

## Verification

Ship recipe tests on fakes (no git):

- `[merge, push]`, merge blocked by a dirty conflict: the screen opens with `Merge` preselected and `CanStash`; the fake
  screen applies stash then merge; push runs; `State` has `Merged`, `MergedBranch`, `Pushed`, `Steps = [merge, push]`.
- The same with no Screen: nothing stashes, `Next = [merge, push]`, `Kept`, and the run is saved with that state.
- `[sign, pr]`: sign replays with `Sign: true`; pr calls `Forge.OpenRunPR`; `State.Signed`, not `Kept`.
- `[merge]` on a diverged base or the wrong current branch: a problem, never a merge commit.
- `[merge, push]` with a push error: no screen opens for push; `Next = [push]`.
- `[]` keeps; `[ask]` opens the screen with no problem and switch blockers filled.
- Resync fake reports moved twice: the screen opens on the ready view, not the recipe.
- A stopped run: `Ship` returns a zero outcome and saves nothing.
- Screen keep after a block: `Next` holds the blocked step and the rest; `ranSteps` holds the ones before it.
- `Land` by hand: stale change copy with a screen offers overwrite, then lands; without a screen returns
  `dirtyTreeError` naming the files; a conflict returns `mergeConflictError` naming the files and the checkout command.
- Recovery rules: table tests from literal preflights for every `CanOverwrite`, `CanStash`, and switch-blocker case.

Real git (`GitRepo` adapter, temp repo): backup moves and restores tracked files, stash and unstash of overlapping
edits, fast-forward refusal on a diverged base, merge conflict aborts cleanly, auto-closed change folder pruned.

cli wiring: `implement` ships through the `App.Land` hook and prints the report after; `commit --merge` with and without
a terminal; `pr` replays before publishing; an auto-closed run lands, cleans up, and prints `closed: <ADR>`.

Old cli land tests stay green through Phase 2 unchanged in what they assert. `go test ./...`, `golangci-lint run`, and
`good-vibes docs lint` pass.

## Risks

- **A reordered side effect loses edits.** Stash, backup, land, and pop must keep their order and their pop-on-failure
  paths. Notice: the old cli tests stay as characterization until Phase 3, and the fake repo records call order so the
  new tests assert it.
- **Printed output drifts.** Progress lines move into ship and follow-ups stay in cli, so a line can print twice or not
  at all. Notice: cli tests assert the full output of each path; `PRHint` keeps the no-screen versus screen split.
- **Ship state drifts.** A field set in the wrong branch changes `status` and the summary. Notice: outcome tests compare
  whole `ShipState` values.
- **Test coverage drops in Phase 3.** Deleting cli tests could drop a case the fakes miss. Notice: the Phase 3 task maps
  each deleted cli test to the ship or adapter test that replaces it in the handoff.
- **Sibling edits.** `start-plan-inputs` edits `internal/cli/implement.go`; this change touches one call site there.
  `land-batch` will call `ship` once it exists.

## TODO

### Phase 1: Move the screen model and recovery rules into ship

Complexity: medium (moves seven types across tui and cli and extracts pure rules without changing behavior)

Risk: low (pure functions and type moves; the compiler and existing cli and tui tests catch drift)

- [x] Add `internal/ship` with the screen model moved from `internal/tui/land.go` (`Action`, `File`, `Problem`,
      `Preflight`, `ScreenOptions`, `PRResult`, `ScreenResult`); `tui.Land` takes and returns them, and `App.Land`,
      `land.go`, and the tui and cli tests use them. Add `internal/ship` to `orchestrated-runs` `covers`.
- [x] Move `blocked`, `switchBlockers`, `preflightView`, the conflict problem, `dirtyTreeError`, and
      `mergeConflictError` into ship as pure functions with table tests over literal `gitx.LandPreflight` values; the
      cli session calls them.

### Phase 2: Ship and land through one module

Complexity: high (moves a 20-field recovery state machine and the recipe loop behind four ports without changing one
outcome)

Risk: high (stashes and moves a person's files in the main checkout; only the unchanged cli tests guard the move)

- [x] Move `landSession` into ship as `session` with `decisions` and `result`; add the `Repo`, `Screen`, and `Forge`
      ports, `NewGitRepo`, and `ship.Land`; `commit --merge` and `--checkout` call `ship.Land` with a tui screen adapter
      and a cli forge adapter and render its `Outcome`. Existing cli land tests pass unchanged in what they assert.
- [x] Add `ship.Ship` and `ship.Replay` with the `Resync` port and `result.shipState`; `implement` and `pr` call them,
      and `ship`, `shipRecipe`, `askShip`, `recordShip`, `resyncForShip`, and `replayForLanding` leave cli. Delete the
      `askLand` line prompt, `AskLandForTest`, and `ShipRecipeForTest`; `ship_resync_test` and the land tests pass.
- [x] Amend `ARCHITECTURE.md` "Entry and flow": add `ship` (Ship recipe, landing recovery, ship state) below `cli`, show
      `tui` rendering ship's screen model, and say in the prose that `cli` holds no landing state.

### Phase 3: Test the recipe on fakes

Complexity: medium (writes fakes and maps each real-git test to its new home)

Risk: medium (test-only, but deleting cli tests can drop a case the fakes miss)

- [x] Add `fakeRepo`, `fakeScreen`, and `fakeForge` in ship tests and the recipe, outcome, and `Land` scenarios from
      Verification; add the `GitRepo` real-git tests for backup, stash, fast-forward refusal, conflict abort, and prune.
- [x] Cut `land_test.go` to cli wiring (implement with the `App.Land` hook, `commit --merge` with and without a screen,
      `pr` replay, auto-closed landing output); delete `ShipScreenForTest` and `ShipWithPublishForTest`; list in the
      handoff which test replaces each deleted one.

## Reviews

- [x] Final review: claude@claude-opus-5-5
