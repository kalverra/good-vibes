# Close-out

## Overview

One pure `PolicyFor(run, cfg)` now answers what limits and choices a run uses. The loop, the resume plan, `runview`,
the feed, and the CLI read that one answer, and the run saves its verify budget, so a config edit no longer splits the
loop from the dashboard. `applyRunSettings`, `landMode`, and the view helpers that re-derived budgets and cadence are
gone.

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
- **Easier:** the loop and the views now agree on a run that has no saved reviewer session but did save a cadence,
  land mode, team count, or verify budget. Before, `landMode`, the resume team chain, and the view cadence helper used
  the saved value while `applyRunSettings` ignored it and the loop read config.
- **Harder:** a policy-owned field read from `opts.Config` inside `orchestrate` still compiles and silently uses the
  live config. Policy ownership is a convention guarded by review, not by the compiler.
- **Harder:** `runview` and the feed build a policy per load, which clones the prompts, review context, and final
  verify checks each time. Rendering a frame is no longer free, though the cost is small.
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
  every field from config, but the old direct readers did not do that: `landMode`, the resume team chain, and the
  view's cadence helper each used a saved cadence, land mode, team count, or budget even when the reviewer session was
  empty. `PolicyFor` now applies those optional fields first and gates only the four a run saves unconditionally.
  Without that, a run that saved a team count or land mode but no reviewer session lost them on resume, which is the
  older-run case the fallback exists for.
- The policy snapshot is built in `Start` after the resume plan writes the team count, but before setup reconciles the
  run's roles. If that reconciliation adopts a new round budget, `Policy.MaxRounds` is stale for the rest of the run.
  Nothing in the loop reads it for rounds, so the effect today is a value a future reader should not trust for the
  live loop.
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
