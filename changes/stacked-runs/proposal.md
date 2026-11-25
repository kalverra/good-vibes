---
slug: stacked-runs
status: proposed
created: 2026-11-13
area: runs
complexity: high
risk: high
---

# Run a dependent change on its dependency's finished branch

## Context

The common batch is three or four changes, proposed and designed together, then implemented at once. Often some of them
build on others, so they carry `depends_on`.

Today a dependency counts as met only when it is **done**: closed out, reviewed by a person, and folded into an ADR. So
`implement` refuses a dependent change until its dependency has gone all the way through landing and closing. A chain of
two changes cannot run in one batch. The person has to come back, land the first, write and review its close-out, run
`done`, and only then start the second.

```mermaid
flowchart LR
  A[implement A] --> AL[land A] --> AC[close-out A<br/>person reviews] --> AD[done A]
  AD --> B[implement B]
  B --> BL[land B] --> BC[close-out B] --> BD[done B]
  classDef wait stroke-dasharray:4 4
  AC:::wait
```

The ADR for `depends_on` chose this gate on purpose: a half-built dependency is what it guards against. But a run that
finished and passed its final gate is not half-built. Its work sits on a branch, approved. Waiting for the close-out and
ADR adds a person's step to the critical path without making the code under B any better.

The same ADR also rejected scheduling dependent changes for the person. That keeps the failure mode: start B too early
and it errors, so the person has to watch A and come back.

## Goals and non-goals

**Why now:** batching is the normal way this repo works, and dependency chains are common in a batch. Today every chain
breaks the batch into serial trips back to the terminal.

**Success looks like:**

- With B depending on A, a person starts both runs at once. B waits, then starts on its own as soon as A's run finishes
  and is approved.
- B's worktree starts from A's finished branch, so B builds on A's code even though A has not landed.
- A failed or stopped A leaves B waiting with a clear reason, never running on half-built code.
- `status`, `watch`, and the panel show B as waiting on A's run, not just on A's status.
- A dependency that already landed or closed works exactly as today.

**Non-goals:**

- Running B in parallel with A. B still needs A's finished code.
- Restacking B when A changes after B starts (for example, PR review fixes on A). The design says how this is detected
  and reported; fixing it stays manual.
- A cross-change job scheduler with priorities or capacity. Machine capacity is `shared-check-slots`' job.
- Landing the stack. That is `land-batch`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    BA[A run finished] --> BL[land + close-out + done A]
    BL --> BB[implement B<br/>from main]
    BX[implement B early] -->|refused| BE[error, come back later]
  end
  subgraph After
    AA[A run finished<br/>and approved] --> AB[B starts from<br/>A's branch]:::new
    AX[implement B early] --> AW[B waits on A's run]:::new
    AW --> AB
  end
  classDef new stroke-width:3px
```

Two moves:

1. **Widen what "met" means for implementation.** A dependency is met when it is done, as today, or when its newest run
   finished with an approved final gate. In the second case, the dependent run's worktree branches from the dependency's
   run branch instead of `HEAD`. With several such dependencies, the design picks how their branches combine, or refuses
   the case with a clear message.
2. **Wait instead of refusing.** When a dependency has a live run, `implement` holds before creating a worktree or
   calling a harness, shows what it waits on, and starts when the dependency finishes. A dependency with no run, or
   whose run stopped or failed, still refuses, naming it.

`done` keeps its stricter rule: B cannot close before A. The ADR only records history that is final.

**Why this way.** The alternative of dropping the gate to "A is implementing" lets B build on code that may still fail
review. Requiring a person to land A first keeps the serial trip. Starting B from main and merging A in later invites
conflicts the run could have avoided. Basing B on A's approved branch is the earliest safe point. A general scheduler is
more than this needs; one wait on named runs is enough.

**Why `hard`.** It changes a safety gate that an ADR set, and it reasons about git branch bases, run states, resume, and
the main-tree-versus-worktree rule the dependency check already depends on. A surface fix would let a dependent run
start on unapproved code.
