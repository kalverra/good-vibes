---
id: adr-landing-module
title: Move the Ship recipe and landing out of cli
type: decision
summary: Move the Ship recipe, landing recovery, and the ship outcome out of cli into one ship module with one entry per caller.
area: runs
touched:
    - ARCHITECTURE.md
    - internal/cli
    - internal/orchestrate
    - internal/ship
    - internal/tui
related:
    - architecture
    - commands
    - herdr
    - orchestrated-runs
    - run-state
closed: "2026-11-30"
---

# Move the Ship recipe and landing out of cli

## Context

The architecture says `cli` parses flags, calls one package, and prints. Landing breaks that rule more than any other
command. One cli file of 1,433 lines runs the whole [Ship recipe](../../../GLOSSARY.md#ship-recipe) and the landing
screen's recovery:

- A session object with about 20 mutable fields drives one landing: the step in flight, the stash and overwrite choices,
  what landed, what merged where, whether a PR opened, and the steps that ran.
- The recipe loop runs steps in order, opens the landing screen at the step that blocks, and resumes the rest after the
  person finishes it.
- The recipe's last act builds the run's ship state field by field, saves the run, and refreshes its summary.
- Turning a git preflight into the problems the screen shows (stale change copy, overlapping edits, files a switch would
  overwrite) is cli code too.

The flow reads 13 different run fields in 74 places, and three of its functions each re-check that the run is done.

Nothing below cli can reach any of this, so every test goes through cli. Four test-only entry points expose one flow
(ship, ship without the resync, ship with a screen, ship with a forge provider). The landing tests run 1,604 lines and
make 109 harness and git setup calls to build real repos with dirty trees, so a test about step order pays for a full
repo. A line prompt that asks "merge, checkout, or later" sits on a path no production caller reaches: every caller
works out "interactive" from the same terminal checks that open the screen, so only tests reach it.

```mermaid
flowchart LR
  IMPL[implement] --> CLI[cli: ship, recipe loop, session,<br/>recovery, ship state, save]:::fat
  COMMIT[commit --merge / --checkout] --> CLI
  PR[pr] --> CLI
  CLI --> ORCH[orchestrate: resync, replay, policy, store]
  CLI --> GITX[gitx: preflight, stash, merge, push]
  CLI --> TUI[tui: landing screen and its types]
  CLI --> PUB[publish via cli PR code]
  TESTS[cli tests: 4 entry points,<br/>real repos only] --> CLI
  classDef fat stroke-width:3px
```

The cost lands on every landing change. `land-batch` plans to land several runs in one pass and would need this loop
from outside cli. Each fix to recovery today means a real-repo test, and the recipe's order, block, and resume rules
have no test that runs without git.

## Goals and non-goals

**Why now:** shipping became a recipe two changes ago, and the recipe grew inside cli. `land-batch` is next, and it
should call a module, not copy a cli loop.

**Success looks like:**

- One ship module owns the Ship recipe: step order, block-and-resume at a step, stash, overwrite, and switch recovery,
  and building and saving the ship state. A caller gives it a run and its ports and gets back what happened.
- cli keeps terminal checks, adapters, and printing. It holds no landing state.
- Recipe tests read like the rule they test: "merge blocked, the screen opens at step 2, the person merges, push runs"
  runs against a fake screen and an in-memory repo, with no git.
- A few real-git tests stay, and they test the git adapter, not step order.
- The landing screen still finishes a run that keeps its branch by hand, through `commit --merge` and
  `commit --checkout`, with the same recovery.
- Output, flags, saved ship state, and git history stay the same for every production path.

**Non-goals:**

- New recipe steps, new recovery actions, or a new landing screen layout.
- Changing what `gitx` asks git, or how the replay writes commits.
- Batch landing. `land-batch` builds on this module; it does not wait on it and this change does not build it.
- Moving the publish flow. The ship module asks a port to open a PR; cli's PR code stays where it is.

## Decision

Add a `ship` module below cli. It owns the Ship recipe and landing recovery behind a small interface: one entry ships a
done run, one lands a run by hand, and one writes a run's branch before `pr` publishes it. It reaches the world through
four ports: the main checkout's git, the landing screen, the forge, and the base resync. The screen's view model moves
with it, so tui renders a model it does not compute, the same split tui already has with orchestrate's drafts.

### Before

```mermaid
flowchart TD
  IMPL[implement] --> CLI[cli: recipe, session, recovery,<br/>ship state, line prompt]:::fat
  COMMIT[commit] --> CLI
  CLI --> TUI[tui: screen + its model]
  CLI --> GITX[gitx]
  CLI --> ORCH[orchestrate]
  classDef fat stroke-width:3px
```

### After

```mermaid
flowchart TD
  IMPL[implement] --> CLI[cli: terminal checks, adapters, print]
  COMMIT[commit] --> CLI
  PR[pr] --> CLI
  CLI --> SHIP[ship: recipe, recovery, ship state]:::new
  SHIP -->|repo port| GITX[gitx adapter]
  SHIP -->|screen port| TUI[tui: renders ship's model]
  SHIP -->|forge port| PUBA[cli PR adapter]
  SHIP -->|resync port| ORCH[orchestrate]
  SHIP --> ORCH
  TESTS[ship tests: fakes] -.-> SHIP
  classDef new stroke-width:3px
```

The line prompt goes. No production caller reaches it, and "no screen" already has a path: the recipe stops, keeps the
branch, and prints the commands that finish it.

The module is named for the Ship recipe, not for landing. The glossary's **Landing** means merging a group lane back
into the run's tree, and naming a run-to-main module after it would blur two terms.

**Why not orchestrate:** tui imports orchestrate, so orchestrate cannot hold the screen's model without tui owning it,
and orchestrate is already the largest package. A separate module keeps the screen's model and the recipe in one place
and keeps tui downstream of both.

**Why not just split the cli file:** smaller files in cli keep the state in cli and the tests on real repos. The point
is a seam that tests can stand on.

**Why these ports and no more:** each port has a fake the new tests use or a second real adapter. The resync port
replaces a test-only entry point that skips the resync. A clock and output writers are plain values, not ports.

**Complexity is high** because the worker must carry a 20-field recovery state machine across a package move without
changing one outcome, and stash, backup, and fast-forward rules hide in its order. **Risk is high** because the module
stashes and moves a person's files in the main checkout, where a slip loses edits, and this change rewrites the tests
that guard it; the design keeps the old cli tests green as characterization until the new ones stand.

The change amends `architecture`: the code map must show the new `ship` module, cli losing landing, and tui rendering
ship's screen model.

## Overview

The Ship recipe, landing recovery, ship state, and the landing screen's model moved out of `cli` into `internal/ship`.
`cli` now builds adapters and renders `ship.Outcome`; `tui` renders a model it no longer computes. The recipe and
recovery tests run on fakes, and a small set of real-git tests cover the `GitRepo` adapter.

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

- Easier: recipe order, block-and-resume, stash, overwrite, and switch recovery are tested against in-memory fakes, with
  no repo setup and no git.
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

- The plan said the recovery rules would leave cli and tui at once. tui's post-recheck rebuild lingered one phase longer
  and rebuilt a `ship.Problem` by hand; it now goes through `ship.ProblemFor` like the preflight path.
- `Land` leaves `Outcome.State` nil and only `Ship` saves `run.Ship`, so cli renders landing follow-ups from flags and
  config. `Land` accepts mode `""` for the screen-with-no-mode path; a manual mode with no screen still returns a
  dirty-tree or conflict error instead of a `Next` list.
- The `Forge` port's branch PR entry takes no branch: `cliForge` reads the checkout after the merge. That keeps the port
  small, but the branch choice is adapter behavior with no fake covering it.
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
- Restore the auto-closed, stale-change, and keep combination as one ship fake scenario; it was a single cli test before
  the split.
- Decide whether the branch PR port should take the landed branch as an argument instead of reading the checkout, and
  make the design and the port agree.
- Propose `land-batch` on top of `ship.Ship` and `ship.Land`; the module now exists for it.

## Docs checked

- docs/guides/herdr.md — still true: it covers the panel, run wall, and `good-vibes commit <slug>` landing, and none of
  that changed; the tui landing screen keeps its layout and keys. (claude@claude-opus-5-5)
- docs/reference/commands.md — still true: `commit --merge|--checkout`, the landing screen keys, the recipe fallback,
  and the no-terminal refusal behave and print as before, and the doc never described the removed line prompt.
  (claude@claude-opus-5-5)
- docs/reference/run-state.md — still true: the turn.go edit only removes a branch that could not run, because
  `stopBlocked` always returns the stop error; the blocker and pending fields and the resync fallback are unchanged.
  (claude@claude-opus-5-5)
