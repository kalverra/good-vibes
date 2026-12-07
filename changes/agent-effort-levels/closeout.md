# Close-out

## Overview

```mermaid
flowchart LR
  subgraph Sources
    CFG["Config: pairs, profiles, final gate"]
    CLI["Role strings with #effort; single-session --effort"]
    TUI["Launchpad, Model Picker (e), Phase Customizer, dashboard"]
  end

  CFG --> ROLE["Role{Harness, Tier, Model, Effort}"]
  CLI --> ROLE
  TUI --> ROLE
  ROLE --> STATE["state.json, resume, feed"]
  ROLE --> TURN["turnRequest: turn effort or Role.Effort"]
  FALLBACK["final.effort and advisor_effort"] -.->|role omits effort| TURN
  STATE -->|effort changes| RESTART["clear saved sessions, restart live agent"]

  TURN --> CL["Claude: --effort"]
  TURN --> OCB["OpenCode batch: --model model#effort"]
  TURN --> OCI["OpenCode interactive: warn and ignore"]
  TURN --> GEN["Generic: {effort} placeholder"]
  TURN --> AGY["Antigravity: effort stays in the model slug"]
```

## Consequences

- **Easier:** A worker and each reviewer can hold different reasoning levels, so a fast worker can pair with a deep
  reviewer without a run-wide setting. Two reviewers on one model at different efforts are now distinct roles, not
  duplicates.
- **Easier:** Effort is set once on the role and then flows through config, saved state, resume, turn building, warming,
  and the TUI, so there is no second place to keep in sync.
- **Easier:** The model picker's `e` key and every role label show the level, which makes a mixed-effort lineup visible
  before a run starts and in the dashboard afterward.
- **Harder:** Orchestrated runs cannot take a blanket `--effort`; effort has to be written on each role as `#<effort>`.
  The flag is rejected with a pointer to the syntax, but a person still has to learn two forms.
- **Harder:** Every effort edit now changes role identity: it clears that role's saved sessions and restarts a live
  hosted agent. Tuning effort mid-run therefore costs the agent's context.
- **Harder:** OpenCode effort needs a model to attach a variant to. Interactive OpenCode cannot apply model or variant
  flags, so an effort set there only produces a warning and falls back to OpenCode's own default.
- **Revisit:** Effort levels are a fixed shared vocabulary, and providers may not support every variant for every model.
  A bad level fails during the turn rather than at config load.

## Alternatives considered

- **Parallel effort keys** (`worker_effort`, `reviewer_efforts`, and similar) were rejected because they drift out of
  sync with reviewer lists, duplicate plumbing across pairs, profiles, flags, and TUI pickers, and cannot tell apart two
  reviewers who share a model but use different efforts.
- **One run-wide effort setting** was rejected because it forces fast workers and deep reviewers onto the same reasoning
  depth, removing the cost control that motivated the change.
- **Separate per-role CLI effort flags** were rejected for the same drift reason. An inline `#<effort>` keeps each role
  one comparable value, so equality, deduplication, resume diffing, and mixed-buffer detection keep working unchanged.
- **A separate effort flag for Antigravity** was rejected because `agy` already encodes effort in model slugs. Passing a
  second level would conflict with the selected model, so Antigravity ignores the suffix and the TUI clears it.
- **Passing an effort flag to interactive OpenCode** was rejected because the upstream interactive command rejects model
  and variant flags. The adapter warns instead, matching the existing interactive model warning.
- **Resolving effort in every turn builder with a helper** was rejected during final review. `turnRequest` now reads the
  role directly and only the final-gate turns pass an explicit fallback, leaving one resolution path.

## Implementation notes

- The design's helper-per-builder sketch was not kept. The shipped rule is that a builder's explicit effort wins, then
  `Role.Effort`; only final reviewers and the final docs pass supply `implement.final.effort` as a fallback. That
  ordering is documented on `turnSpec.effort`.
- Role labels initially grew two suffix helpers. They were collapsed into `roleEffortLabel` and `roleIdentityLabel`, so
  the "harness default with an effort" case is named once.
- `config.EffortLevels` is an exported mutable slice shared by validation, parsing, flags, and the TUI. It is meant to be
  read-only; use `config.ValidateEffort`.
- The OpenCode adapter resolves its default model from the process environment itself, so callers that pass a custom
  environment still get the fallback from the adapter.
- Restoring the picker notes that Phase 2 had trimmed pushed `docs/concepts/implement-sessions.md` one line over its
  concept cap, so the doc carries a justified `budget.max_lines` override. A future trim can remove it.
- An interactive OpenCode role with a non-empty effort warns on every such run. That is honest, but users who keep
  effort set on a role that sometimes runs interactively will see the warning repeatedly.

## Follow-ups

- **Probe per-model effort support or publish a support table** so an unsupported OpenCode variant fails at config load
  or picker time instead of during the turn.
- **Expose effort in the single-session start choice.** It still names only the default harness, so role effort there
  only applies when a picker or injected preview supplies a selection; `--effort` is the normal single-session path.
- **Replace exported mutable `config.EffortLevels`** with an accessor or fixed array so callers cannot mutate the shared
  vocabulary.
- **Show effort-adjusted cost estimates in the Model Picker** so a person can weigh a level against price before a run,
  not only after it.
- **Reduce interactive OpenCode warning noise**, for example by naming the ignored level once per run or pointing at the
  headless runner and the harnesses that honor effort.
