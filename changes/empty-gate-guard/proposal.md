---
slug: empty-gate-guard
status: implementing
created: "2026-12-04"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-04T15:46:57Z"
area: orchestration
complexity: low
risk: low
---

# Refuse an orchestrated run that has no checks to run

## Context

A repo that has not run `gv-configure` has no checks in `[implement.verify]` or `[implement.final.verify]`. An
orchestrated run still starts. The plan prints `final verify none`, the worker prompt says "This project configures no
checks", and the only gate step is the built-in `gv-fix`. Nothing tests the worker's code except the reviewer reading
the diff.

The README sells deterministic gates. A newcomer who skips setup gets a run with none, spends money on it, and learns
about the gap only if they read one line of the plan.

```mermaid
flowchart LR
  REPO[repo without gv-configure] --> RUN[orchestrated run starts]
  RUN --> GATE[gate: gv-fix only]
  GATE -.->|no tests, no lint| REVIEW[reviewer reads diff]
```

## Goals and non-goals

**Why now:** the team release invites people to try an orchestrated run, and most will try it before configuring checks.

**Success looks like:**

- An orchestrated run refuses to start when neither gate has a project check, and says to run `gv-configure` (or
  `good-vibes guide configure`).
- A person who really wants a run without checks turns the refusal off in config, the same way as any readiness check.
- The start screen and `--print` show the same refusal before a harness launches.
- Interactive sessions are unaffected: they run no gate, and their prompt already tells the agent to run the tests.

**Non-goals:**

- Guessing checks from the repo. That stays `gv-configure`'s job.
- Requiring a minimum set of checks, or judging whether the configured ones are good.

## Decision

Add a built-in readiness pre-check that fails an orchestrated start when neither the verify gate nor the final gate has
a project check. Its remedy names `gv-configure`, and it can be disabled like any other pre-check.

```mermaid
flowchart LR
  subgraph Before
    B1[orchestrated start] --> B2[run with gv-fix only]
  end
  subgraph After
    A1[orchestrated start] --> A2{project checks?}:::new
    A2 -->|none| A3[refuse: run gv-configure, or disable the pre-check]:::new
    A2 -->|some| A4[run]
  end
  classDef new stroke-width:3px
```

**Why this way.** Pre-checks already carry a name, a remedy, and a `disabled` switch, and they already run before a
harness launches, so the refusal and the opt-out need no new mechanism. A warning alone is easy to miss in a plan the
person did not ask to read. Refusing in every mode, interactive included, would block the cheapest way to try the flow.

**Why `low` complexity.** One built-in check that reads config the start plan already resolves, wired into an existing
seam.

**Why `low` risk.** The worst mistake refuses a run that has checks, or allows one that has none; both show in the start
plan, and characterization tests on the start plan cover each case.
