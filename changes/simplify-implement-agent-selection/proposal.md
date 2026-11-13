---
slug: simplify-implement-agent-selection
status: implementing
created: "2026-11-13"
accepted_by:
    - Adam
accepted_at: "2026-11-13T13:48:12Z"
effort: medium
---

# Simplify implement agent selection

## Context

The orchestrated `implement` start screen is organized around individual phases. To use one worker throughout a change,
a person edits a phase, then copies that lineup to the others. The final gate is another row to understand and edit.
This puts the uncommon case—different agents for different phases—ahead of the common case of one worker and one
reviewer for the whole run.

Agent identity is also harder to scan than it needs to be. Model choices, phase summaries, and role cards show abstract
tier markers such as `mid` and `top` beside the harness and model. The marker is a configuration alias, not another
model, yet it competes with the two facts a person needs: which harness will run and which model it will use.

## Goals and non-goals

**Why now:** picking agents is the first decision in an orchestrated run. It should take two obvious choices in the
common case, without requiring knowledge of roster shortcuts or tier aliases.

**Success looks like:**

- The first agent choice asks which worker and which reviewer to use, then applies those choices across the run by
  default, including reviews the final gate inherits from the run.
- A clear optional path still allows individual phases and the final gate to use different agents.
- Model choices and selected-agent summaries use the harness and resolved human model name, with no tier marker. A model
  without a known human name uses its readable model id instead.
- Existing configurations, profiles, saved rosters, and resumes retain their selected agents and review behavior.

**Non-goals:**

- Removing tier aliases from configuration or command-line agent selection. They remain valid ways to choose a model;
  only their extra presentation in the TUI goes away.
- Removing multiple reviewers, per-phase rosters, review cadences, profiles, or effort-based lineups.
- Changing how agents execute, how reviews work, or which model a configured tier resolves to.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BStart[Start screen] --> BPhase[Select a phase]
    BPhase --> BEdit[Edit worker and reviewers]
    BEdit --> BCopy[Copy lineup to other phases]
    BPhase --> BFinal[Edit final gate separately]
    BModel[Agent identity] --> BTier[Harness + tier marker + model]
  end

  subgraph After
    AStart[Start screen] --> ADefault[Which worker and which reviewer?]:::new
    ADefault --> AApply[Apply across the run]:::new
    AApply --> AException{Need an exception?}
    AException -->|No| ARun[Start run]
    AException -->|Yes| AIndividual[Edit one phase or final gate]
    AIndividual --> ARun
    AModel[Agent identity] --> AName[Harness + human model name]:::new
  end

  classDef new fill:#d4f4dd,stroke:#2a7
```

Make the run-wide worker and reviewer lineup the primary workflow. Choose those agents first, use them for every phase,
and let the final gate follow its normal inheritance rules. Keep the phase roster as the customization view for people
who need exceptions, rather than making everyone start there.

At the same time, make every agent label resolve to its concrete identity: harness plus human model name. Preserve the
underlying role selection, so a tier alias still selects the same model but no longer appears as a competing label.

This beats removing per-phase selection because mixed lineups are useful for changes with phases of different
difficulty. It beats keeping the current copy-to-all shortcut because the common setup should be the default, not an
extra command. Effort is medium: the change spans agent display, shared and per-phase editing, final-gate inheritance,
and resume state, so it must preserve lineup contracts across those views while simplifying their presentation.
