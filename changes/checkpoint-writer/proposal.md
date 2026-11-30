---
slug: checkpoint-writer
status: implementing
created: "2026-11-30"
summary: Give the lane one Checkpoint module that every checkpoint write goes through, so callers name the kind and the facts and the module owns the rest.
area: orchestration
complexity: high
risk: medium
---

# One Checkpoint writer

## Context

A run writes a [checkpoint](../../GLOSSARY.md#checkpoint) at nine points: an approved task, a phase review fix, a phase
handoff, a landed group phase, an integration round, a base sync, the final gate fix, auto-close, and the run summary.
Each point has its own function, and each repeats the same recipe: snapshot the worktree under a hidden ref, read the
`## Commit` note, clear the step, append or rewrite a checkpoint record, refresh the
[conflict forecast](../../GLOSSARY.md#conflict-forecast), and then commit, materialize, or wait.

The copies have drifted, and nothing says which differences are on purpose:

- The lane's writers clear the step through the lane recorder and take usage from the lane's window. The runner's
  writers set the step on the run record by hand and take usage as an argument.
- The sync checkpoint never refreshes the forecast. Auto-close never clears the step, so the run record keeps saying
  `closeout` while the close saves.
- The handoff and summary re-snapshots change the newest tree but skip the forecast.
- The final gate and auto-close materialize at once; landing, integration, and sync leave it to their caller.
- Ref names are built in four places: the lane's ref helper and three hand-written format strings, one with a suffix.

Every new checkpoint concern has fanned out across the copies. Commit messages touched five writers in two commits, the
saved step touched four, and the forecast touched six. Each time, one writer was missed or done differently.

```mermaid
flowchart LR
  LANE[lane: task, phase fix, handoff] --> S1[snapshot + note + step + record + forecast + commit]
  RUN[runner: landing, integration, sync, final, close, summary] --> S2[snapshot + note + step + record + forecast? + materialize?]:::drift
  S1 & S2 --> STATE[run record and hidden refs]
  classDef drift stroke-dasharray:4
```

## Goals and non-goals

**Why now:** the `role-turn` change wants to hand finished turns to one place that records them, and every future
checkpoint field would otherwise land nine times. The lane recorder and the materialize operation, which this module
calls, are settled.

**Success looks like:**

- One Checkpoint module on the lane writes every checkpoint. A caller names the kind, the phase, the commit note or
  text, and any usage it carries. The module owns the ref name, the commit note, the usage source, clearing the step,
  the forecast, and whether to commit now or leave it to the caller.
- Each difference between kinds lives in one table in that module, with a reason beside it.
- The design states, for each drift above, whether it is a bug to fix or an intended difference to keep.
- Table tests, one row per kind, drive the module against a temp git repo and check the ref, the record, the step, the
  usage source, the forecast, and the commit call.
- Refs, commit messages, replayed history, and the `state.json` layout stay the same.

**Non-goals:**

- Changing how checkpoints become commits. That is the materialize operation from `run-branch-materialize`.
- Changing what the lane recorder owns from `lane-recorder`, or its lock rule.
- The base sync's rebase of earlier checkpoints, and how landing merges a lane.
- The worker and reviewer turn flow. That is `role-turn`, which builds on this change.
- New checkpoint kinds or new `Checkpoint` fields.

## Decision

Give the lane one Checkpoint module that every checkpoint write goes through, so callers name the kind and the facts and
the module owns the rest.

```mermaid
flowchart LR
  subgraph Before
    B1[approve] --> BW1[own recipe]
    B2[phase fix] --> BW2[own recipe]
    B3[handoff] --> BW3[own recipe]
    B4[landing, integration] --> BW4[own recipe]
    B5[sync] --> BW5[own recipe, no forecast]
    B6[final] --> BW6[own recipe + materialize]
    B7[close] --> BW7[own recipe, step kept]
    B8[summary] --> BW8[own recipe, no forecast]
  end
  subgraph After
    A1[approve, phase fix, handoff] --> CP[lane: Checkpoint module<br/>kind table: ref, note, usage,<br/>step, forecast, commit]:::new
    A2[landing, integration, sync] --> CP
    A3[final, close, summary] --> CP
    CP --> REC[lane recorder]
    CP --> MAT[materialize]
  end
  classDef new stroke-width:3px
```

The module lives on the lane because the run lane and every group lane already write checkpoints there, and the runner
reaches the run lane in one call. A shared helper function that every writer calls was the obvious alternative; it would
remove the copied lines but leave each caller choosing step, usage, forecast, and commit, which is where the drift came
from. Putting the kind table on the runner instead would make group lanes reach back up for refs and usage windows the
lane already owns.

`complexity` is high: the worker must hold git snapshot state, the lane recorder's lock rule, the order of base moves
and replays in a sync, and close's rollback in mind at once, and a uniform-looking fix hides a regression in any of
them. `risk` is medium: checkpoints are persistent state that replay turns into commits, but the existing run, sync,
commit plan, and auto-close tests exercise every kind end to end, and the new table tests pin each rule.
