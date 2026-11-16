---
slug: resume-final-gate
status: implementing
created: "2026-11-16"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-16T17:20:46Z"
effort: medium
---

# Recover stopped runs past the last task

## Context

When a run stops in the final gate (for example, after hitting `max_rounds` with open review issues), every task in the
design's TODO is already checked off. Running `good-vibes implement <slug> --run <id>` interactively fails before the
resume screen even opens, printing `all tasks in "<slug>" are done; run good-vibes done <slug>`.

That advice is wrong and contradictory: `good-vibes done` refuses because the run is still unfinished, and the branch
still has unfixed review issues. Worse, passing `--max-rounds` with `--run` or `--resume` is rejected up front, even
though bumping the round budget is the most common way to recover a run that ran out of rounds.

```mermaid
flowchart LR
  STOP[run stops in final gate<br/>all tasks checked] --> RESUME[implement --run id]
  STOP --> BUDGET[implement --run id --max-rounds N]
  RESUME --> ERR1[error: all tasks are done<br/>tells person to run done]
  BUDGET --> ERR2[error: --max-rounds applies<br/>to a new run only]
```

## Goals and non-goals

**Why now:** hitting `max_rounds` in the final gate is a normal failure mode on hard changes, and today's resume path
tells the person to close an unapproved change instead of recovering it.

**Success looks like:**

- Resuming a stopped run whose TODO tasks are all checked off opens the resume preview (or continues directly with
  `--no-pick`) at the saved post-task stage (final gate or integration) instead of claiming the change is done.
- Passing `--max-rounds` (and recovery agent flags when appropriate) on `--resume` or `--run` works cleanly, both
  interactively and with `--no-pick`, instead of failing with a new-run-only error.
- Only a run with no unfinished post-task gate or integration—or a fresh `implement` with no active run—reports that all
  tasks are done.

**Non-goals:**

- Changing how `max_rounds` is counted during a run.
- Enforcing review approval before `good-vibes done` (handled separately in `review-gate-checks`).
- Auto-retrying past `max_rounds` without a person resuming the run.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BR[implement --run id] --> BI[inspect TODO only]
    BI -->|all tasks checked| BE[refuse: run done]
    BM[implement --run id --max-rounds N] --> BERR[refuse: new run only]
  end
  subgraph After
    AR[implement --run id] --> AI[inspect run state and TODO]
    AI -->|gate or integration open| AP[open resume preview at gate]:::new
    AM[implement --run id --max-rounds N] --> AO[apply budget to resumed run]:::new
  end
  classDef new stroke-width:3px
```

Make the resume path aware of post-task run stages (the final gate and parallel-group integration) instead of treating
an all-checked TODO as finished. When a run stopped in a gate or integration, building the resume brief skips the "all
tasks done" error and focuses the preview on that stage. Allow `--max-rounds` on `--resume` and `--run` so a person can
raise the budget from the command line when recovering a stalled run.

**Why this way.** Checking run state alongside the TODO keeps the fix in one place rather than forcing people to know
`--no-pick` or edit `state.json` by hand. Rejecting `--max-rounds` on resume made sense when only the preview could edit
a lineup, but command-line recovery is faster and works in scripts and `--no-pick` runs too.

**Why `medium`.** The change spans CLI flag validation, the inspect/brief builder, the resume preview TUI, and
orchestrator resume state, so the implementer must keep interactive and `--no-pick` resume paths consistent across task,
integration, and final-gate stops.
