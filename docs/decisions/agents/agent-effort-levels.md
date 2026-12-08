---
id: adr-agent-effort-levels
title: Enable effort level inputs for agents
type: decision
summary: Carry an optional effort level on every agent role across config, flags, the Launchpad, and all harness adapters.
area: agents
touched:
    - internal/cli
    - internal/config
    - internal/feed
    - internal/harness
    - internal/orchestrate
    - internal/tui
related:
    - commands
    - config
    - configuration
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-07"
---

# Enable effort level inputs for agents

## Context

Today, almost every agent turn in `good-vibes` runs with no effort level set. Only two narrow paths pass one: the
planning advisor and final-gate reviewers. Workers, task and phase reviewers, the final worker, close-out turns, and
single-session runs cannot ask for a reasoning level at all.

On the adapter side, only Claude forwards effort. OpenCode supports model variants in its batch CLI (`#variant`), and
the generic adapter takes a command template, yet both ignore effort today. Antigravity exposes effort levels directly
as separate model slugs (such as `claude-sonnet-5-5-medium` and `gemini-4-neon-high`), so selecting an Antigravity model
already selects its effort.

When `good-vibes` omits effort, the harness picks its own default. In a recent `release-cadence` run, `reviewer-1` fell
back to `Claude Sonnet 5.5 (Max, Default Fallback)` and spent $0.41 across 577k tokens—72% of the $0.57 run—while the
worker spent $0.16 (28%) across 3.8M tokens. Anyone pairing a cheap worker with a stronger reviewer hits this on every
orchestrated run, with no way in config, flags, or the Launchpad to pin a reviewer or worker to `medium` or `high`.

## Goals and non-goals

**Why now:** Orchestrated runs are built to keep quality high on a budget by pairing fast workers with strong reviewers.
Letting a reviewer silently fall back to `max` effort defeats that cost control on every phase review.

**Goals:**

- Every agent role—worker, each reviewer independently, final worker, final reviewers, close-out worker, planning roles,
  and single-session runs—can specify an optional effort level (`low`, `medium`, `high`, `xhigh`, `max`, or unset for
  the harness default).
- A person can set effort in config (plain settings, pairs, profiles, and final gate), via CLI flags, and interactively
  in the Launchpad, Model Picker, and Phase Customizer.
- Saved run state keeps each role's effort across resumes, and changing a role's effort restarts its live hosted agent
  so the new level takes effect.
- Harnesses that take effort separately forward it: Claude passes its effort flag, OpenCode appends the effort as a
  model variant in batch mode (and warns consistently in interactive mode where model and variant flags are
  unsupported), and the generic adapter exposes it as a template placeholder. Antigravity keeps effort encoded in its
  model slugs and ignores a separate effort setting rather than conflicting with the chosen model.
- Existing final-gate and advisor effort settings continue to act as fallbacks when a role omits effort of its own.

**Non-goals:**

- Querying harnesses at runtime for per-model supported effort tables or hiding effort choices per model.
- Estimating or displaying effort-adjusted token prices in the Model Picker.
- Working around upstream interactive CLI flags that a harness does not support (such as OpenCode interactive model and
  variant selection).
- Changing how `complexity` and `risk` ratings select pairs, round budgets, or review cadence.

## Decision

Attach an optional effort level directly to each agent role and forward it through every harness adapter, so every place
that configures, picks, saves, or runs an agent controls its reasoning depth without parallel settings.

### Before

```mermaid
flowchart LR
  CFG[Config, flags, Launchpad] -->|harness + model only| ROLE[Worker & phase reviewers]
  FINAL[Final gate & advisor settings] -->|effort only here| FROLE[Final reviewers & advisor]
  ROLE -->|no effort| REQ[Harness request]
  FROLE -->|effort| REQ
  REQ -->|forwarded| CL[Claude]
  REQ -.->|dropped| OC[OpenCode]
  REQ -.->|dropped| GEN[Generic]
  REQ -.->|encoded in model slug| AGY[Antigravity]
```

### After

```mermaid
flowchart LR
  CFG[Config, flags, Launchpad, Phase Customizer] -->|harness + model + optional effort| ROLE[Every role]
  FALLBACK[Final gate & advisor fallback effort] -.->|when role omits effort| ROLE
  ROLE -->|effort on request| REQ[Harness request]
  REQ -->|effort flag| CL[Claude]
  REQ -->|model variant in batch / warn interactive| OC[OpenCode]
  REQ -->|template placeholder| GEN[Generic]
  REQ -.->|encoded in model slug| AGY[Antigravity]
```

Carrying effort on the role itself beats separate parallel keys (such as a worker effort key beside a reviewer effort
list), because parallel arrays drift out of sync with reviewer lists, duplicate plumbing across pairs, profiles, flags,
and TUI pickers, and cannot tell apart two reviewers on the same model at different effort levels. It also beats a
single run-wide effort setting, which would force fast workers and deep reviewers onto the same reasoning depth instead
of letting people tune each role for cost and quality.

**Complexity (`medium`):** The change coordinates one concept across several seams—role parsing, layered config and
saved state, four harness adapters, CLI flags, and the Launchpad TUI—requiring consistent role-identity and resume
contracts across packages without introducing subtle concurrency or git invariants.

**Risk (`medium`):** Mistakes could misformat harness CLI arguments, break saved-run compatibility, or confuse TUI
selection, and while unit and fake-adapter tests cover parsing, flags, and state round-trips, real harness CLI behavior
and interactive TUI flows have only partial automated coverage.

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
- `config.EffortLevels` is an exported mutable slice shared by validation, parsing, flags, and the TUI. It is meant to
  be read-only; use `config.ValidateEffort`.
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

## Docs checked

- docs/concepts/configuration.md — still true: the fix only reworded the `FinalConfig.Effort` comment in `config.go` and
  the final-gate prose in `defaults.toml`. The doc covers config merge order and names no effort or role keys, so
  nothing in it changed. (docs:claude@claude-sonnet-5-5)
- docs/guides/herdr.md — updated
