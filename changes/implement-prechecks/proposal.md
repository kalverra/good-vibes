---
slug: implement-prechecks
status: implementing
created: "2026-11-24"
accepted_by:
    - adam
accepted_at: "2026-11-24T15:29:59Z"
amends:
    - architecture
complexity: medium
risk: medium
---

# Check run readiness before starting agents

## Context

A `deep-lens` run stopped after 11 seconds with 0 of 4 tasks done and no checkpoints. The focus gate had denied the
work, but `implement` discovered that only after starting a worker. A condition known before the run cost setup time,
agent spend, and a manual recovery cycle.

There is no user- or repo-defined readiness pass before a run starts. A closed focus gate, a missing tool, or an
unauthenticated service waits until an agent trips over it. People can wrap `implement` in their own scripts, but the
binary neither enforces those checks nor presents their failures consistently.

```mermaid
flowchart LR
  START[implement starts] --> AGENT[agent starts and spends tokens]
  AGENT --> CHECK{known readiness failure}
  CHECK --> STOP[run stops before useful work]
  STOP --> PERSON[person fixes the environment<br/>and resumes]
```

## Goals and non-goals

Orchestrated runs are meant to work without a person watching every turn. A run should not spend tokens when a known,
cheap check can prove that it cannot proceed.

Success looks like this:

- User config can define pre-checks for every repo, such as the focus gate, and a repo can add its own readiness checks.
  Both sets contribute to the effective pre-check list.
- Each check has a useful name and remediation guidance. A failure says what is not ready and what to do next.
- `implement` runs pre-checks after lifecycle and dependency gates, immediately before creating a run or starting
  agents. Resume uses the same readiness rule without repeating work that already completed.
- Failures are reported together. A failed readiness pass creates no agent turn and spends no model tokens.
- Passing checks stay fast and produce little noise; failing checks are visible in interactive and plain output.
- The configuration and failure output are covered by automated tests, including the combination of user and repo
  checks.

Non-goals:

- Guaranteeing that a run never blocks. Pre-checks catch known conditions; they cannot predict every question or
  failure.
- Turning pre-checks into setup scripts that mutate the repo or machine. They are fast, read-only readiness checks.
- Auto-answering agent questions, auto-approving permissions, or bypassing a focus gate.
- Replacing task or final verification gates. Readiness answers "can this run start?"; verification answers "is the work
  correct?".
- Sharing machine-wide check capacity. Pre-checks are lightweight and do not use the verification slot pool.
- Changing blocked-agent notifications or recovery. That is `implement-blockers`.

## Decision

### Before

```mermaid
flowchart LR
  START[implement] --> AGENT[start agent]
  AGENT -->|known readiness failure| STOP[stop after spending tokens]
  STOP --> PERSON[person fixes and resumes]
```

### After

```mermaid
flowchart LR
  USER[user pre-checks] --> READY[readiness pass NEW]
  REPO[repo pre-checks] --> READY
  GATES[existing start and dependency gates] --> READY
  READY -->|all failures + remedies| PERSON[person]
  READY -->|ready| RUN[create run and start agents]
  classDef new stroke-width:3px
  class READY new
```

Add a configurable readiness pass to `implement`, using the existing config layers. User and repo settings each
contribute named, read-only commands with remediation guidance. The binary runs the effective set as one pass, reports
all failures together, and starts no agents until every check passes.

This beats relying on agents to discover known environment problems, which wastes tokens and repeats the same failure
across runs. It beats an external wrapper because `implement` can enforce the same ordering for interactive,
orchestrated, and resumed runs and can present one consistent result. It beats automatic remediation, which would turn a
readiness probe into an unreviewed setup action.

Complexity is medium: the worker must coordinate config merging, command execution, start and resume ordering, and
several output modes, but the change adds no concurrent run state or agent protocol. Risk is medium: a mistake can block
valid runs or let an unready run start, but it does not touch git history or live turn state, and config, CLI, and
orchestration tests can cover the behavior directly.

This amends `architecture` because orchestration gains a readiness responsibility before run creation, and the config
layering diagram gains a new consumer.
