---
id: adr-implement-prechecks
title: Check run readiness before starting agents
type: decision
summary: '### Before ### After Add a configurable readiness pass to `implement`, using the existing config layers.'
touched:
    - ARCHITECTURE.md
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/implement
    - internal/orchestrate
related:
    - architecture
    - commands
    - config
    - glossary
    - implement-sessions
    - orchestrated-runs
area: orchestration
closed: "2026-11-24"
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

## Overview

`implement` now judges readiness before it spends anything. User and project config each contribute named, read-only
checks. One runner merges them, runs the enabled set in name order, and returns every failure with its output and
remedy. Both execution paths call it once, after the existing gates and before any mutation.

```mermaid
flowchart TD
  USER[user config<br/>implement.pre_checks] --> MERGE[merge by name]
  REPO[project config<br/>implement.pre_checks] --> MERGE
  MERGE --> SORT[enabled checks, name order]
  SORT --> RUN[RunPreChecks<br/>per-check timeout, keep going]
  RUN -->|any failure| REPORT[one report:<br/>name, output, remedy]
  REPORT --> PERSON[person fixes the environment]
  RUN -->|ready| SINGLE[runSingle]
  RUN -->|ready| ORCH[orchestrate.Start]
  SINGLE --> MARK[MarkStarted, then harness]
  ORCH --> CLAIM[claim run, record, worktree, agents]
  classDef new stroke-width:3px
  class MERGE,SORT,RUN,REPORT new
```

## Consequences

- Easier: a known-bad environment fails before an agent starts, so no tokens are spent on a run that cannot proceed.
- Easier: one report lists every unready condition, with each check's output and the configured remedy, so a person
  fixes them in one pass instead of discovering them one agent turn at a time.
- Easier: a user-wide check covers every repo, and a project tunes or disables one entry without copying the table.
- Easier: sessions, orchestrated starts, and resumes share one runner and one ordering rule, so the behavior and its
  tests cannot drift apart.
- Harder: a bad user-wide check blocks every project until someone edits or disables it, and the failure appears at
  start rather than at the point of use.
- Harder: readiness adds latency before every start and resume, up to one timeout per configured check, and passing
  checks print nothing, so a slow check is indistinguishable from a stall.
- Revisit: whether readiness deserves a progress line in interactive output. The change kept passing checks silent to
  meet the noise goal, and that trade-off is the one most likely to annoy a person waiting on a slow command.
- Revisit: whether the readiness report should also drive blocked-agent recovery. `implement-blockers` still owns that
  path, so a run that blocks mid-flight does not reuse these remedies.

## Alternatives considered

- **Reuse the verify gate.** Rejected: the gate owns fixing checks, changed-field filtering, pass reuse, snapshots, and
  parallel reads. Readiness would either inherit rules that do not apply to environment checks or force its options
  through the gate. A separate runner keeps both contracts clear.
- **Configure a plain command list.** Rejected: config lists replace wholesale, so a project list would erase the user's
  global checks. Named tables reuse the existing map merge, so a project can add, override one key, or disable an entry.
- **Gate only new orchestrated runs.** Rejected: it misses the single-session path that motivated the change and lets a
  resume trip the same environment failure again. Readiness is an environment fact, so every attempt re-reads it.
- **Call the runner from the CLI instead of the library start.** Rejected: direct `orchestrate.Start` callers would
  bypass the gate. Putting the call in `Start`, and not in `runOrchestrated`, gives one execution per attempt.
- **Add automatic fixes or a bypass flag.** Rejected: that turns a readiness probe into an unreviewed setup action. A
  person edits or disables a wrong check in config instead.

## Implementation notes

- The plan assumed a per-check timeout bounded a hung check. Killing the shell does not kill a grandchild that still
  holds the output pipe, so the executor waits at most two seconds past the timeout before returning. Without that, a
  check that starts a daemon can outlive its own deadline.
- Checks run from the main project root, not from a run worktree, and before the worktree exists. A check cannot depend
  on run-specific state, which is deliberate: readiness asks whether the machine and repo are usable, not whether a
  particular run is set up.
- The checks are current merged config, read fresh on every start and resume. Editing a check between attempts changes
  the next judgment without touching saved run state; a failed resume compares byte-identical.
- The command reference was wrong in the first docs round: it placed pre-checks before the start screen and implied that
  confirming alone marked a change `implementing`, which contradicts the guard. The config reference also read as if
  only sessions were gated. Both now describe the shared readiness pass and the actual ordering.
- `docs/reference/config.md` sits at its raised 900-line budget after adding the pre-check section. The next section
  there needs a split or a renewed reason for the limit.

## Follow-ups

- Show a single interactive progress line per running check, such as `checking focus…`, while keeping a passing run to
  one line of output. This needs a quiet-mode decision so orchestrated output and `--print` stay unchanged.
- Ship a worked focus-gate pre-check, in defaults or the config reference, so the `deep-lens` failure that motivated
  this change is covered without each person writing the command and remedy from scratch.
- Decide whether a future dependency wait must re-run readiness after the wait. Today dependencies gate before checks,
  so a wait that blocks for minutes could leave the readiness result stale.
- Fold the readiness report into `implement-blockers` so a blocked agent and an unready start name conditions and
  remedies the same way.
