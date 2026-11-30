---
slug: landing-module
status: implementing
created: "2026-11-30"
accepted_by:
    - adam
accepted_at: "2026-11-30T21:46:26Z"
summary: Move the Ship recipe, landing recovery, and the ship outcome out of cli into one ship module with one entry per caller.
area: runs
amends:
    - architecture
complexity: high
risk: high
---

# Move the Ship recipe and landing out of cli

## Context

The architecture says `cli` parses flags, calls one package, and prints. Landing breaks that rule more than any other
command. One cli file of 1,433 lines runs the whole [Ship recipe](../../GLOSSARY.md#ship-recipe) and the landing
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
