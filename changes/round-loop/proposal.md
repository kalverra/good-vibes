---
slug: round-loop
status: implementing
created: "2026-11-17"
effort: hard
---

# One round loop for tasks, phase reviews, integration, and the final gate

## Context

A run spends rounds in four places: a task, a phase review, an integration, and the final gate. Each place has its own
copy of the same loop: check for a stop, check the round and gate budgets, run a worker turn, verify, write feedback on
a failure, review, and checkpoint or go round again.

The copies drift. Only the final gate saves its stage, and it checks its budgets before a fix turn while the others
check at the top of every pass. Each copy words its own stop reasons. Which budget a copy spends depends on fields that
integration and the final gate set on the lane and reset when they return, and every event the lane sends reads them. So
the meaning of "verify failed too many times" depends on which caller set the lane last.

```mermaid
flowchart TD
  T[task] --> LT[own loop]
  P[phase review] --> LP[own loop]
  I[integration] --> LI[own loop]
  F[final gate] --> LF[own stage machine]
  I -. sets budget and log name on the lane .-> LANE[lane]
  F -. sets budget and fail limit on the lane .-> LANE
  LT --> LANE
  LP --> LANE
  LI --> LANE
  LF --> LANE
```

The lane module is the most-changed file in the repo: 22 of the last 200 commits. Round and budget rules can be tested
only by running a whole run. The run test file is 6,385 lines, and about 20 of its tests exist only to check budgets on
one of the four paths.

## Goals and non-goals

**Why now:** every recent change to rounds, budgets, resume, or the final gate had to edit two to four copies. The
designed `shared-check-slots` change edits the verify step that all four call.

**Success looks like:**

- One round loop decides when to stop, which budget a failure spends, when to write and remove feedback, and when to
  save. The task, phase review, integration, and final gate each describe their steps to it.
- No caller sets budget, failure-limit, or log-name fields on the lane. Only the round loop names the active budget, for
  exactly as long as it runs.
- Round and budget rules have their own tests that do not start a run.
- A run behaves exactly as it does today: the same stop reasons, the same saved state, the same log names, and the same
  resume points. Every existing run test passes unchanged.

**Non-goals:**

- Changing any budget rule, default, stop message, or the state file format.
- One module for reviewer fan-out. The four reviewer callers stay as they are; that is a follow-up.
- One checkpoint contract. The four checkpoint writers stay as they are; that is a follow-up that the round loop makes
  easier.
- Changing how group lanes walk their phases or land.

## Decision

Before:

```mermaid
flowchart LR
  T[task] --> W1[worker / verify / review / budgets]
  P[phase review] --> W2[worker / verify / review / budgets]
  I[integration] --> W3[worker / verify / review / budgets]
  F[final gate] --> W4[verify / fix / review stages / budgets]
```

After:

```mermaid
flowchart LR
  T[task] --> S[round spec]
  P[phase review] --> S
  I[integration] --> S
  F[final gate] --> S
  S --> RL[[round loop: stop checks, budgets, feedback, save, resume stage]]:::new
  RL --> W[worker turn]
  RL --> V[verify]
  RL --> R[review]
  classDef new fill:#d4f4dd,stroke:#2a7
```

Add a round loop module inside orchestration. Each caller hands it a spec: its label, its budgets, its round limit, its
gate-failure limit, the stage to start at, and its worker, verify, review, and approve steps. The loop owns the order of
steps and every budget change. The final gate's verify, fix, and review stages become the loop's stages, so its saved
stage still resumes where it stopped. Feedback goes either to the lane's feedback file or to the final gate's record,
behind one seam with those two adapters.

This beats a shared helper for each step: the bugs live in how the steps are ordered and which budget they spend, and a
helper per step leaves that in four places. It beats merging the four places into one function with flags, which would
keep the override fields under a new name. Effort is hard: the loop is a resumable state machine whose saved stages,
counters, and stop reasons must match today's exactly across four callers, and a surface refactor that looks right can
change a resume point.

No high-level doc needs an amendment. The orchestration module's job does not change, and "round loop" is a new glossary
term.
