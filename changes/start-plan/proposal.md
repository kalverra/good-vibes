---
slug: start-plan
status: implementing
created: "2026-11-17"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-20T17:38:00Z"
amends:
    - architecture
effort: medium
---

# Plan a new run's setup in one place

## Context

Before a new run starts, good-vibes decides five things: which profile it uses, each phase's lineup, the roster, the
final gate's lineup, and the team count. It reads config, the named profiles, the change's effort ratings, the flags,
and the person's edits on the start screen. A resume already gets this from one plain value, the resume plan, which the
orchestrator builds and the screen edits. A new run has no such value. Its rules are split across three packages:

```mermaid
flowchart LR
  FLAGS[flags] --> CLI
  CFG[config and profiles] --> CLI
  subgraph CLI[cli: implement command]
    P1[profile from effort, rule 1]
    P2[profile from effort, rule 2]
    CH[start choices]
    PR[--print rebuilds the roster]
  end
  subgraph TUI[tui: start screen]
    FILL[roster fill-in]
    FIN[final gate: which edits win]
    RB[round budget fallback: 3]
  end
  ORCH[orchestrate: roles, final gate, resume plan]
  CLI --> TUI
  CLI --> ORCH
  TUI --> ORCH
```

What this costs:

- **Two rules for one mapping.** Effort maps to a profile in two functions with different fallback code. One picks the
  run's profile before config loads; the other picks each phase's profile and returns nothing when profiles were not
  loaded. Config validation keeps them in step today, not the code.
- **Three paths for one answer.** The start screen, `--no-pick`, and `--print` each build the default lineup and roster
  their own way. They agree today because a person checked by hand, not because one rule produces all three.
- **Run rules in a view.** The start screen decides how the final gate inherits from the roster and which edits win. It
  also repeats the resume rule "the last phase with tasks", which the orchestrator already owns. Its 8,300 lines of
  tests reach into private form fields (`form.final` 58 times, `form.roster` 50 times), so any form refactor breaks
  tests that are really about run rules.
- **A budget that disagrees with config.** The form falls back to a round budget of 3 in six places, while the embedded
  default is 2. Every caller passes a validated budget today, so no run sees it. The rule is still wrong, and a new
  caller that passes zero would get it silently.

The resume plan ADR (`resume-plan`) named the next step: "Split `roleForm` into a plan model and a view. Worth doing."

## Goals and non-goals

**Why now:** the implement command and the start screen are among the most-changed files in the repo. Every new setting
(effort, cadence, teams, final reviewers) has had to land in all three places.

**Success looks like:**

- One orchestrator function plans a new run from its inputs. The start screen, `--no-pick`, and `--print` all show its
  answer.
- Start-screen edits go through the same module, which owns roster fill-in, how the final gate follows the roster, and
  which edits win. The form keeps focus, cursor, and rendering.
- Planning rules are tested as plain values, with no terminal, cobra, or form internals.
- The round budget has one source: the run's config.
- The CLI's implement command parses flags, loads config and profiles, and prints. ARCHITECTURE.md's "cli stays thin"
  holds again.

**Non-goals:**

- Changing what any screen shows or any run does, apart from removing the dead budget fallback.
- Changing the review plan wording (the `Review:` line, `LineupSummary`). That is a separate change.
- Folding the tier-to-model and harness-option helpers into config.
- Changing the resume plan's rules. A resume keeps `PlanResume`; this change only shares its "last phase with tasks"
  rule and its edit path with the new-run plan.
- Touching the round loop, review fan-out, or checkpoints inside a run.

## Decision

Add a **start plan** to the orchestrator, beside the resume plan. One pure function turns config, the loaded profiles,
the change brief, and the flags into the start choices and the one the screen opens on. A small draft value, made from a
choice or from a resume plan, takes the person's edits and returns the lineup, roster, final gate, and team count the
run starts with.

```mermaid
flowchart LR
  subgraph Before
    direction LR
    C1[cli: profile, choices, print] --> T1[tui: fill-in, final rules]
    C1 --> O1[orchestrate]
    T1 --> O1
  end
  subgraph After
    direction LR
    C2[cli: flags, load, print] --> SP[[orchestrate: start plan and draft]]:::new
    T2[tui: render and send edits] --> SP
    SP --> RUN[orchestrate: Start]
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

This beats keeping the rules in the CLI and passing the answer down. The form would still need the final gate and
fill-in rules for every edit, so they would stay split. It beats a new package because the start plan uses the
orchestrator's roles, roster, and final gate types and sits next to the resume plan, which follows the same pattern.

Effort is medium. The rules are already written and must not change, so the work is tracing every caller and proving the
screen, `--no-pick`, `--print`, and resume give the same answers as before. The draft's edit rules need careful reading
across the CLI, the form, and the orchestrator, but no new concurrency or git state.

The change amends `architecture` because it moves the start screen's planning rules from `cli` and `tui` into
`orchestrate`, and the code map should say that `tui` renders and edits a plan it does not compute.
