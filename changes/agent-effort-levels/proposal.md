---
slug: agent-effort-levels
status: implementing
created: "2026-12-07"
summary: Carry an optional effort level on every agent role across config, flags, the Launchpad, and all harness adapters.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-07T21:47:29Z"
area: agents
complexity: medium
risk: medium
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
