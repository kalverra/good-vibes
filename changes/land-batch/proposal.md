---
slug: land-batch
status: proposed
created: 2026-11-13
complexity: high
risk: medium
depends_on: [stacked-runs, ship-runs]
area: runs
---

# Land a batch of finished runs onto one branch in one step

## Context

On a PoC or solo project, every change in a batch should end up on one branch, usually `main`. Today each run lands on
its own. With `implement.final.land = "ask"`, every run opens its own landing screen when it ends, at its own time. With
`none`, the person runs `good-vibes commit <slug> --merge` once per change. Either way it is one change at a time:

- Landing four runs means four screens or four commands, in an order the person must work out from `depends_on`.
- Each branch was cut from an older `HEAD`, so every landing after the first makes a merge commit.
- A conflict between two changes shows up only at the third or fourth step.
- Two runs set to `land = "merge"` that finish close together both write to the main checkout. Nothing serializes them.

```mermaid
flowchart LR
  R1[run A ends] --> S1[landing screen A]
  R2[run B ends] --> S2[landing screen B]
  R3[run C ends] --> S3[landing screen C]
  S1 & S2 & S3 --> M[main checkout<br/>no order, no lock,<br/>merge commits]
```

## Goals and non-goals

**Why now:** batches are the normal flow, and `stacked-runs` adds stacked branches that are harder still to land by
hand. Landing is the last step before a person reviews, so friction here is felt on every batch.

**Success looks like:**

- One command, and one screen on a terminal, lands every finished run in a batch: the listed slugs, or all finished
  runs.
- It lands in dependency order and stops at the first change that conflicts, naming it, with the rest still on their
  branches.
- Each change goes on top of the one before it, as its own group of commits, with no merge commit unless a person picks
  one.
- Only one landing touches the main checkout at a time, whether it comes from the batch command, `commit`, or a run's
  own `land` setting.
- Runs in a batch can skip their own landing screen and wait for the batch landing.

**Non-goals:**

- Pushing branches or opening PRs. That is `publish-prs`.
- Resolving code conflicts between changes. The flow stops and hands off, as the landing screen does today.
- Re-running checks after each change lands. The design may offer it as an option, not a default.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[run A] --> BS1[screen A]
    B2[run B] --> BS2[screen B]
    BS1 & BS2 --> BM[main, merge commits,<br/>no lock]
  end
  subgraph After
    A1[run A] --> Q[finished, waiting<br/>to land]:::new
    A2[run B] --> Q
    Q --> L[one batch landing<br/>in dependency order,<br/>under a lock]:::new
    L --> AT[main: A, then B,<br/>linear]
  end
  classDef new stroke-width:3px
```

Add a batch landing step that reuses today's landing preflight and recovery, extended from one run to an ordered list.
Each change is replayed on top of the one before instead of on its old base. A project-wide landing lock, like the run
claim, wraps every path that writes the main checkout.

**Why this way.** A script around `commit --merge` cannot order by dependencies, cannot replay onto the new tip, and
still races. Reusing the landing screen keeps one place where landing safety lives.

**Why `hard`.** It replays and reorders git history across several branches, extends the landing safety rules to a
sequence, and adds a lock shared by every landing path. Mistakes here lose work or land the wrong code.
