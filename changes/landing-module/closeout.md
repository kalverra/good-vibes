# Close-out

## Overview

The Ship recipe, landing recovery, ship state, and the landing screen's model moved out of `cli` into
`internal/ship`. `cli` now builds adapters and renders `ship.Outcome`; `tui` renders a model it no longer computes.
The recipe and recovery tests run on fakes, and a small set of real-git tests cover the `GitRepo` adapter.

```mermaid
flowchart LR
  subgraph before[Before]
    B1[cli] --> B2[recipe loop, 20-field session,<br/>recovery rules, ship state, line prompt]
    B1 --> B3[tui: screen and its model]
    B1 --> B4[gitx, orchestrate, publish]
    T1[cli tests: four entry points,<br/>real repos only] -.-> B1
  end
  subgraph after[After]
    A1[cli: terminal checks,<br/>adapters, print] --> A2[ship: Ship, Land, Replay<br/>recipe, recovery, ship state]
    A2 -->|Repo| A3[GitRepo over gitx]
    A2 -->|Screen| A4[tui renders ship's model]
    A2 -->|Forge| A5[cli publish adapter]
    A2 -->|Resync| A6[orchestrate]
    T2[ship tests: fake repo, screen, forge] -.-> A2
    T3[real-git tests] -.-> A3
  end
```

## Consequences

- Easier: recipe order, block-and-resume, stash, overwrite, and switch recovery are tested against in-memory fakes,
  with no repo setup and no git.
- Easier: one module answers what a ship or landing did. `land-batch` can call `ship.Ship` and `ship.Land` instead of
  copying a cli loop.
- Easier: the recovery summary, reasons, and rules live in `ship.ProblemFor`, so the screen and a post-recheck rebuild
  cannot drift apart.
- Easier: `cli/land.go` fell from 1,433 to 406 lines and holds no landing state.
- Harder: a landing change now spans `ship` plus the adapters in `cli`, and the seam means a behavior can be right in
  `ship` and still render wrong in cli.
- Harder: output is split. Progress lines come from `ship`; recipe commands, the land-later pair, the close step, and
  the PR hint come from cli, so keeping them in sync takes two places.
- Revisit: the cli adapters (`cliScreen`, `cliForge`) are thin but only partly tested, and the no-screen versus screen
  split is carried by one `PRHint` field rather than by the port shape.

## Alternatives considered

- **Keep the flow in `orchestrate`.** Rejected because `tui` imports `orchestrate`; the screen's model would have to
  stay in `tui` with a translation layer, or `orchestrate` would own a view model.
- **Split `cli/land.go` into smaller cli files.** Rejected because the state and the real-repo tests would stay in cli;
  the point was a seam tests can stand on.
- **Translate a ship model to tui types in cli.** Rejected as a second copy of seven types behind a field-by-field
  mapper with no behavior of its own.
- **No `Repo` port, temp repos only.** Rejected because a step-order test would still pay for a full repo; the fake is
  used by most of the new tests, so the port is exercised.
- **Add a Clock port.** Rejected; `Now func() time.Time` carries no behavior worth a fake.
- **Keep the `askLand` line prompt.** Removed because no production caller reached it; "no screen" already keeps the
  branch and prints the commands that finish it.

## Implementation notes

- The plan said the recovery rules would leave cli and tui at once. tui's post-recheck rebuild lingered one phase
  longer and rebuilt a `ship.Problem` by hand; it now goes through `ship.ProblemFor` like the preflight path.
- `Land` leaves `Outcome.State` nil and only `Ship` saves `run.Ship`, so cli renders landing follow-ups from flags and
  config. `Land` accepts mode `""` for the screen-with-no-mode path; a manual mode with no screen still returns a
  dirty-tree or conflict error instead of a `Next` list.
- The `Forge` port's branch PR entry takes no branch: `cliForge` reads the checkout after the merge. That keeps the
  port small, but the branch choice is adapter behavior with no fake covering it.
- `Ship` saves state even when a screen or preflight error ends the recipe, matching the old cli behavior; a resync or
  replay failure returns before saving. `Resync: nil` skips the base sync, which is how the fake-backed recipe tests
  keep a settled base.
- Safety rests on two test shapes: the fake repo records call order so stash, backup, merge, and pop stay in order, and
  the `GitRepo` tests use a fixed git identity and ignored global config so they are hermetic.
- `MergeConflictError` exposes its fields for cli's matcher. They must stay in sync with the conflict problem if it
  gains detail.

## Follow-ups

- Add a direct test for `cliForge`: the run and branch PR labels, `OpenRunPR`, and `OpenBranchPR` against a fake
  provider, since the port fake covers `ship` and `publish_test` covers only the publish calls beneath it.
- Cover the checkout-mode stale overwrite and the no-screen dirty-tree refusal. Both share the merge path today, and
  only merge is asserted.
- Restore the auto-closed, stale-change, and keep combination as one ship fake scenario; it was a single cli test
  before the split.
- Decide whether the branch PR port should take the landed branch as an argument instead of reading the checkout, and
  make the design and the port agree.
- Propose `land-batch` on top of `ship.Ship` and `ship.Land`; the module now exists for it.
