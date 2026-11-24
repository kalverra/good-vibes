---
slug: run-policy
status: implementing
created: "2026-11-23"
accepted_by:
    - adam
accepted_at: "2026-11-24T00:48:42Z"
complexity: medium
risk: medium
---

# One effective run policy for the loop and every view

## Context

A run's limits and choices come from two places: what the run saved, and the config on disk. Each question is "use the
saved value if there is one, else config, else a default." Today five places answer that question on their own:

- `orchestrate` copies saved settings over the config at start and on resume, then the loop reads config fields
  directly. The lane reads the review cadence and the verify budget, and the task, phase-review, and integration loops
  each repeat the verify budget sum.
- The resume plan applies the same copy, then works out the team count with its own fallback chain.
- `runview` has its own helpers for round budget, final round budget, cadence, and verify budget, and its final gate
  check mixes saved and live config.
- The status feed recomputes the verify budget from config, even though the run view already carries it.
- `land` works out the land mode with its own saved-then-config-then-ask chain.

The rules drift. The verify budget (`implement.verify.max_fails`) is not saved with the run, so the loop holds the value
from when it started while `runview` and the feed re-read config on every frame. Edit the config mid-run and the
dashboard, `status`, and the Herdr panel show a budget the loop is not using. A resume then silently adopts the new
value, unlike the cadence, land mode, teams, and final gate, which a resume keeps. The final gate's verify budget is
saved (inside the final verify config), so only the run-wide one is missing.

```mermaid
flowchart LR
  STATE[saved run settings] --> APPLY[orchestrate: copy saved over config]
  CFG[config on disk] --> APPLY
  APPLY --> LOOP[lane and round loops read config fields]
  APPLY --> RESUME[resume plan: own teams chain]
  STATE --> VIEW[runview: own budget and cadence helpers]
  CFG --> VIEW
  CFG --> FEED[feed: own verify budget]
  STATE --> LAND[land: own land mode chain]
  CFG --> LAND
```

## Goals and non-goals

The run view ADR made `runview` the one reader that assembles run state, but the rules it uses to read the saved
settings are still copied in each caller. A shared rule fixes the drift in one place and gives tests one seam.

Success looks like this:

- One pure function in `orchestrate` takes a run and the fallback config and returns the run's effective policy: round
  budget, final round budget, verify budget, review cadence (run-wide and per phase), team count, land mode, and the
  other saved settings.
- The loop, the resume plan, `runview`, the feed, and `land` read that policy. None of them re-derives a fallback chain.
- The run saves its verify budget, so the dashboard and the loop agree after a mid-run config edit, and a resume keeps
  the value like it keeps the rest. A run saved before the field falls back to config, as older runs do for cadence and
  teams.
- Tests pin the fallback rules once, through the policy, instead of in each caller.

Non-goals:

- Turning checkpoints into commits, or the run's commit and branch-head fields. That is `run-branch-materialize`.
- The close step, auto-close status, and the "what next after landing" answer. That is `close-step`.
- Which roles and models a phase runs, the roster, and the resume plan's role rules. The policy reads the saved roster
  for cadence only; picking lineups stays where it is.
- Changing what a resume keeps or re-reads, beyond saving the verify budget.
- New config keys, or changing any default.

## Decision

Add a run policy: one read-only answer to "what limits and choices does this run use," built from the saved run and the
fallback config. The copy-onto-config step goes away. The loop holds the policy and reads it; every view reads the same
policy through `runview`; `land` and the resume plan ask it too.

### Before

```mermaid
flowchart LR
  STATE[saved run] --> APPLY[copy onto config]
  CFG[config] --> APPLY
  APPLY --> LOOP[loop]
  APPLY --> RESUME[resume plan]
  STATE --> VIEW[runview helpers]
  CFG --> VIEW
  CFG --> FEED[feed]
  STATE --> LAND[land]
  CFG --> LAND
```

### After

```mermaid
flowchart LR
  STATE[saved run + verify budget NEW] --> POLICY[run policy NEW: one pure read]
  CFG[config fallback] --> POLICY
  POLICY --> LOOP[loop]
  POLICY --> RESUME[resume plan]
  POLICY --> VIEW[runview]
  VIEW --> FEED[feed]
  POLICY --> LAND[land]
```

A pure function beats a method on `Run` because the fallback needs config, and `Run` should stay a record. It beats
keeping the config mutation because a mutated config hides which value came from the run, and views cannot share it
without loading the whole loop. It beats only saving the verify budget because the next saved field would drift the same
way.

Complexity is medium: the rules are simple, but the worker must hold the loop, the resume plan, `runview`, the feed, and
`land` in context and keep each old-run fallback exactly as it is. Risk is medium: a wrong fallback changes a live run's
budgets or a resume's cadence or land mode, and adds a field to the saved run record, but the existing resume, runview,
feed golden, and land tests cover most of these paths, and the design adds table tests for the policy itself.

This change overlaps `land-batch`, which reads each run's land mode; it should read it from the run policy. It does not
change a module's responsibility or a defined term, so it amends no high-level doc. It coins the glossary term "Run
policy", which needs no declaration.
