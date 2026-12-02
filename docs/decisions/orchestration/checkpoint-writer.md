---
id: adr-checkpoint-writer
title: One Checkpoint writer
type: decision
summary: Give the lane one Checkpoint module that every checkpoint write goes through, so callers name the kind and the facts and the module owns the rest.
area: orchestration
touched:
    - GLOSSARY.md
    - internal/orchestrate
related:
    - config
    - glossary
    - orchestrated-runs
    - run-state
closed: "2026-11-30"
---

# One Checkpoint writer

## Context

A run writes a [checkpoint](../../../GLOSSARY.md#checkpoint) at nine points: an approved task, a phase review fix, a
phase handoff, a landed group phase, an integration round, a base sync, the final gate fix, auto-close, and the run
summary. Each point has its own function, and each repeats the same recipe: snapshot the worktree under a hidden ref,
read the `## Commit` note, clear the step, append or rewrite a checkpoint record, refresh the
[conflict forecast](../../../GLOSSARY.md#conflict-forecast), and then commit, materialize, or wait.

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

## Overview

Every checkpoint write now goes through one lane method, `lane.checkpoint`, with a `kindRules` table naming why each
kind exists and how it differs. The nine writers call it with a kind and their facts; the module owns the ref, message,
commit note, phase, step clear, usage source, forecast, and commit. The move also fixed the close and summary
step-clearing bugs and the missing handoff and summary forecast refreshes.

```mermaid
flowchart LR
  subgraph before [Before]
    B1[task, phase fix, handoff] --> L[lane writers:<br/>step via recorder,<br/>usage window]
    B2[landing, integration,<br/>sync, final, close, summary] --> R[runner writers:<br/>step by hand,<br/>usage passed in]
    L --> D[drifted forecast,<br/>step, and ref code]
    R --> D
  end
  subgraph after [After]
    A1[task, phase fix, handoff] --> CP[lane.checkpoint]
    A2[landing, integration, sync,<br/>final, close, summary] --> CP
    CP --> K[kindRules: replace, usage,<br/>forecast, commit, rollback,<br/>final, close]
    K --> REC[lane recorder:<br/>step and usage]
    K --> FC[conflict forecast]
    K --> MAT[materialize now<br/>or defer to caller]
  end
```

Refs, commit messages, replayed history, and the `state.json` layout are unchanged, so existing runs need no migration.

## Consequences

- **Easier:** A checkpoint concern lands in one place. Adding a field, changing a commit note, or fixing a rule is one
  edit instead of nine.
- **Easier:** Ref formatting now lives only in `checkpointRef` and `checkpointRefName`. No caller builds a
  `refs/good-vibes/...` string.
- **Easier:** The step clears the same way for every kind, after a successful snapshot, under the lane recorder's lock.
  A failed or rejected write leaves the step, record list, usage window, and forecast untouched, and tests pin each
  case.
- **Easier:** Auto-close and the summary no longer leave `closeout` on the saved record, and a handoff or summary
  re-snapshot now refreshes the forecast instead of saving one that describes a tree that is gone.
- **Harder:** Only the behavior flags live in `kindRules`. A kind's name, ref suffix, message, commit text, and phase
  still sit in five switches, so a new kind touches the table plus those switches.
- **Harder:** Callers no longer control the ordering. The sync kind's "no forecast, no commit" is correct only because
  `finishSync` moves the base and clears the forecast after the write; a future reorder there fails silently.
- **Revisit:** Whether the five switch helpers should become columns on the kind table, so a new kind is one row.
- **Revisit:** Whether a base sync should compute a forecast against the new tip instead of clearing it.

## Alternatives considered

- **A shared helper function.** All nine writers would call it, but each caller would still choose the step, usage
  source, forecast, and commit. That choice is where the drift started, so the helper would hide the copied lines and
  keep the bug surface.
- **The module on the runner.** Group lanes would have to reach back to the runner for their ref tag and usage window,
  which the lane already owns. The runner reaches the run lane in one call, so the lane is the cheaper home.
- **One method per kind.** Nine methods would be nine small seams, and the kind table would spread back across them
  instead of staying one reviewable table.
- **An exported type.** Nothing outside `orchestrate` writes checkpoints, so exporting the module would widen the API
  without a caller.
- **Keep each drift as its own call-site decision.** The design ruled on each drift instead: sync's missing forecast and
  the deferred commits are intended, while the close and summary step bugs and the missing re-snapshot forecasts were
  fixed. Leaving the decisions at the call sites would let the next writer pick differently again.

## Implementation notes

- The design's table had one "Name and ref" column, but a sync records its name as `sync` and its ref as
  `sync-<short target>`. The module needed a separate ref-name step, `checkpointRefName`, so two replayed syncs never
  overwrite one ref.
- `kindRules` holds only the behavior flags. `checkpointName`, `checkpointRefName`, `checkpointMessage`,
  `checkpointText`, and `checkpointPhase` remain switches keyed by kind. The table is the contract for behavior, not the
  whole kind definition.
- `recordClose`, `saveIntegrationCheckpoint`, and `foldSummary` survive as thin wrappers. They own the `Plan.Apply`
  callback, the integration report line, and the one-call body; the design's promise that their bodies collapse holds,
  but the function names remain.
- A replace kind with no matching last checkpoint, including a handoff on another phase, returns the zero `Checkpoint`
  and no error. Callers must not treat that as a write; the new test pins the cross-phase case.
- A failed snapshot now leaves the step set. The old handoff writer cleared it before snapshotting; the module clears it
  only after a successful snapshot, which is the safer order and matches every other failure path.
- Runner kinds clear the step through `l.setStep("")`, which takes the run lock. Every caller runs outside `r.mu`, the
  same condition `refreshForecast` already required, and the group, sync, final, and auto-close tests pass under
  `-race`.
- Close's phase is computed inside the module through `closeCheckpointPhase`, so the module keeps one phase decision
  seam rather than letting the caller and the module disagree.
- The docs budget for `orchestrated-runs.md` rose from 1290 to 1295 lines to fit the new "Checkpoint kinds" paragraph.

## Follow-ups

- **Make the kind table the whole kind definition.** Fold name, ref suffix, message, commit text, and phase into
  `kindRules`, so adding a kind is one row plus a table-test row instead of edits in six places.
- **Settle the remaining wrappers.** Either inline `recordClose`, `saveIntegrationCheckpoint`, and `foldSummary` into
  their callers, or document them as the intended caller seams; today they are neither clearly one nor the other.
- **Remove the sync ordering trap.** Have `finishSync` compute the forecast after the base moves, or add an invariant
  test that fails if a base sync ever leaves a forecast behind, so the rule cannot silently go stale.
- **Pin a failed replace commit.** A handoff or summary whose commit fails keeps its updated record and hidden ref,
  unlike close, and leaves the branch to a later materialize; add a test row that makes that choice explicit, or roll
  the record back like close if that is the safer rule.
