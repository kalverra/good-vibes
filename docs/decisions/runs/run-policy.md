---
id: adr-run-policy
title: One effective run policy for the loop and every view
type: decision
summary: 'Add a run policy: one read-only answer to "what limits and choices does this run use," built from the saved run and the fallback config.'
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/feed
    - internal/orchestrate
    - internal/runview
related:
    - commands
    - config
    - glossary
    - herdr
    - orchestrated-runs
area: runs
closed: "2026-11-24"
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

## Overview

One pure `PolicyFor(run, cfg)` now answers what limits and choices a run uses. The loop, the resume plan, `runview`, the
feed, and the CLI read that one answer, and the run saves its verify budget, so a config edit no longer splits the loop
from the dashboard. `applyRunSettings`, `landMode`, and the view helpers that re-derived budgets and cadence are gone.

```mermaid
flowchart TB
  subgraph Before
    S1[saved run] --> A1[copy saved over config]
    C1[config on disk] --> A1
    A1 --> L1[loop]
    A1 --> R1[resume plan]
    S1 --> V1[runview: own budget and cadence helpers]
    C1 --> V1
    C1 --> F1[feed: own verify budget]
    S1 --> D1[land: own land chain]
    C1 --> D1
  end
  subgraph After
    S2[saved run incl. verify budget] --> P2[PolicyFor: one pure read]
    C2[config fallback] --> P2
    P2 --> L2[loop: one runner snapshot]
    P2 --> R2[resume plan]
    P2 --> V2[runview]
    V2 --> F2[feed]
    P2 --> D2[land and status]
  end
```

## Consequences

- **Easier:** adding a setting a run keeps has one place to do it. Save the field, add it to `Policy`, and every reader
  gets the same fallback without a new chain.
- **Easier:** the dashboard, `status`, the Herdr panel, and the loop agree after a mid-run config edit, because the
  verify budget is saved with the run and read back through the policy.
- **Easier:** `opts.Config` is no longer mutated at start or resume, so a loop site that reads it gets the config it
  loaded rather than a copy patched with run state. The fallback rules are pinned once in a policy table test.
- **Easier:** the loop and the views now agree on a run that has no saved reviewer session but did save a cadence, land
  mode, team count, or verify budget. Before, `landMode`, the resume team chain, and the view cadence helper used the
  saved value while `applyRunSettings` ignored it and the loop read config.
- **Harder:** a policy-owned field read from `opts.Config` inside `orchestrate` still compiles and silently uses the
  live config. Policy ownership is a convention guarded by review, not by the compiler.
- **Harder:** `runview` and the feed build a policy per load, which clones the prompts, review context, and final verify
  checks each time. Rendering a frame is no longer free, though the cost is small.
- **Revisit:** the four fields a run saves unconditionally (reviewer session, review context, prompts, final verify)
  still pass through the `hasSettings` gate, so a record with a saved budget but no reviewer session takes those four
  from config.
- **Revisit:** views read `Policy.MaxRounds` while the loop reads the live lineup's budget. A mid-run edit to a roster
  entry changes the loop's next round before the dashboard shows it. The dashboard budget means "the budget the run
  started with," which is what the field already meant.

## Alternatives considered

- **Keep `applyRunSettings` and have views call it.** It hides which value came from the run, and a view would need a
  full config copy per frame to read two numbers.
- **Methods on `Run`.** The fallback needs config, and `Run` stays a record with no config dependency.
- **Save only the verify budget.** That fixes one symptom; the next saved field would drift the same way, and the five
  read chains would still need to stay in step.
- **Put the roster in `Policy`.** Skipped because the roster changes at phase boundaries while lanes run, so the policy
  would stop being a safe snapshot. `PhaseCadence` takes the roster as an argument instead.
- **Keep `runview`'s helpers as the shared rule.** Rejected because `orchestrate` cannot import `runview`, and the loop
  and resume plan need the rule before a view exists.

## Implementation notes

- The plan was wrong about where the `hasSettings` gate belongs. It said a run with no saved reviewer session takes
  every field from config, but the old direct readers did not do that: `landMode`, the resume team chain, and the view's
  cadence helper each used a saved cadence, land mode, team count, or budget even when the reviewer session was empty.
  `PolicyFor` now applies those optional fields first and gates only the four a run saves unconditionally. Without that,
  a run that saved a team count or land mode but no reviewer session lost them on resume, which is the older-run case
  the fallback exists for.
- The policy snapshot is built in `Start` after the resume plan writes the team count, but before setup reconciles the
  run's roles. If that reconciliation adopts a new round budget, `Policy.MaxRounds` is stale for the rest of the run.
  Nothing in the loop reads it for rounds, so the effect today is a value a future reader should not trust for the live
  loop.
- `PlanResume` still copies the saved final verify onto a local planning config, because `PlanFinal` decides whether a
  gate exists by reading `cfg.Implement.Final.Verify`. Everything else the policy owns reaches the role rules as an
  argument. `resolveFinalLineup` still passes the unmutated config to `PlanFinal`; that is harmless because it returns
  early on a resume and a new run's policy equals its config.
- `Start` still sets `opts.Config.Implement.Teams` from `--teams` for a new run before the claim, so
  `settingsFromConfig` records the picked count. This is the one deliberate config mutation left.
- `configMaxRounds` falls back to the raw `implement.max_rounds` when the role lineup does not resolve, so a broken
  config can show a 0 round budget in a view, as the old helper did.
- The final review also added a context check after a load in `watchLoop` and moved the saved-budget note for the
  generated config table into `defaults.toml`. Both came from the final checks, not the plan.

## Follow-ups

- Move `land-batch` onto the policy: it should read each run's land mode from `orchestrate.PolicyFor(run, cfg).Land`
  rather than rebuilding the chain this change deleted.
- Retire the `hasSettings` gate field by field: give saved settings a per-field presence rule, or a saved-settings
  version marker, so a saved empty value is distinguishable from an unset one and the four unconditional fields stop
  depending on the reviewer session being set.
- Pass the policy's final verify into `PlanFinal` and `ResolveFinalRoles` instead of copying it onto a planning config,
  so `PlanResume` never builds a second effective config.
- Build the runner's policy after `applyRunRoles`, or rebuild it when the run's saved budgets change, so
  `Policy.MaxRounds` and `Policy.FinalMaxRounds` describe the lineup in force.
- Add a check that flags a read of a policy-owned field from `config.Config` inside `orchestrate`, so policy ownership
  has a test instead of depending on review attention.

## Docs checked

- docs/guides/herdr.md — still true: it describes the `verify n/m` pill and per-phase cadence; both still show, now from
  the saved budget and roster-then-run cadence, and no passage names a config source. (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the resume, `status`, and land passages describe saved lineups and settings
  winning over config, which the policy now does for older runs too. (claude@claude-sonnet-5-5)
