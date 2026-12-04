---
id: adr-empty-gate-guard
title: Refuse an orchestrated run that has no checks to run
type: decision
summary: Add a built-in readiness pre-check that fails an orchestrated start when neither the verify gate nor the final gate has a project check.
area: orchestration
touched:
    - internal/cli
    - internal/config
    - internal/orchestrate
    - internal/tui
related:
    - commands
    - config
    - configuration
    - getting-started
    - herdr
    - implement-sessions
    - orchestrated-runs
closed: "2026-12-04"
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

## Overview

A new orchestrated run now refuses to start when neither gate has a project check, and the same refusal appears in
`--print` and on the start screen. One predicate, `GateChecksProblem`, feeds all three surfaces, and each start choice
evaluates it against the final-gate config that choice will actually run.

```mermaid
flowchart LR
  subgraph Before
    B1[new orchestrated start] --> B2[run with gv-fix only]
  end
  subgraph After
    A1[new orchestrated start] --> P{GateChecksProblem}
    P -->|a check in either gate| A2[run]
    P -->|none, require_checks true| A3["refuse at Start\nno record, claim, or worktree"]
    P --> A4["--print: blocked: remedy"]
    P --> A5["start screen: ⛔ per choice"]
    P -.->|resume keeps saved settings| A2
  end
  classDef new stroke-width:3px
```

## Consequences

- **Easier:** A newcomer learns about missing checks before a run spends money, and the plan, screen, and `Start` give
  the same answer.
- **Easier:** A person who wants an unverified run sets `implement.require_checks = false` in config, a profile,
  `--set`, or the environment, the same way as other readiness settings.
- **Easier:** The refusal reuses the existing built-in check list, so it combines with failed configured pre-checks and
  leaves no partial run behind.
- **Harder:** Existing repos without project checks will have their next new orchestrated run refused until they
  configure a check or opt out. This is the intended break for a PoC.
- **Harder:** Tests and fixtures that start runs with a bare config now need the opt-out; the shared helpers set it, so
  a surface test must deliberately turn the gate back on.
- **Revisit:** Whether a check in either gate is enough, or whether an empty verify gate with a final-only check should
  still warn.

## Alternatives considered

- **Warn only, never refuse.** Rejected because the warning is one line among many in a plan most people never print,
  and a run that starts is hard to stop before it costs money.
- **Hard error in `PrepareStart`.** Rejected because it would stop `--print` from showing the rest of the plan and
  prevent the start screen from opening, hiding the profile and final-gate choices that might add the missing check.
- **Count the built-in `gv-fix` step as a check.** Rejected because it formats and regenerates; it tests nothing.
- **Guess checks from the repo.** Rejected because that is `gv-configure`'s job, and guessing would hide setup gaps
  rather than surface them.
- **Invent a `[implement.pre_checks.project_checks]` entry with `disabled`.** Rejected because built-in checks have no
  config entry, and a fake entry would need a `run` command and confuse the merge rules. A dedicated
  `implement.require_checks` key is simpler.
- **Refuse interactive sessions too.** Rejected because interactive sessions run no gate, their prompt already tells the
  agent to run the tests, and blocking them removes the cheapest way to try the flow.

## Implementation notes

- The design planned one `PreparedStart.Gate` evaluated against the base config. That went stale the moment a profile,
  rating overlay, or risk overlay added a final-verify check: the plan and screen warned about a refusal that `Start`
  would not make. The shipped version puts `Gate` on each `StartChoice`, evaluated with that choice's applied
  `FinalConfig`, and the plan prints the default choice's gate. The design's stated risk was real and is fixed rather
  than left as a known limitation.
- `RequireChecks` lives on `ProfileConfig` as well as `ImplementConfig`, because the design promises a profile can set
  it. It follows the normal layering, including `--set` and `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS`.
- Limits a user or maintainer will hit:
  - The check asks only that some check exists in either gate. A single final-verify check passes even if the verify
    gate stays empty, so per-task verification can still be absent.
  - A resume never re-evaluates the gate; it keeps the settings the run saved, even if the project later removes all
    checks.
  - Interactive and single-session choices are unaffected and hide the `⛔` line by design.
  - The shared CLI test harness injects `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false`, so a test of the default-on
    behavior must override it explicitly.

## Follow-ups

- **Require a per-task check:** Propose a change that refuses or warns when `implement.verify` is empty but
  `implement.final.verify` has a check, so a run cannot pass the gate while every task goes untested.
- **Make the harness default match production:** Propose replacing the CLI test harness's injected
  `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false` with per-fixture opt-outs, so new tests exercise the default-on gate
  unless they say otherwise.
- **Teach the configure skill to verify the gate:** Propose having `gv-configure` end by checking that at least one gate
  has a check, so a repo that runs the skill cannot finish setup in the state the new refusal rejects.

## Docs checked

- docs/concepts/configuration.md — still true: it describes the layer order, env naming, and profile overlay, and names
  no key. `implement.require_checks` is a plain bool that rides those rules, and the key list lives in
  `reference/config.md`, which this change updated. (docs:claude@claude-sonnet-5-5)
- docs/concepts/implement-sessions.md — not judged
- docs/guides/herdr.md — still true: it covers the panel, wall, and runner, and the start screen only in passing
  (`enter` starts the run, choose a mode and press `s`). The new `⛔` gate warning under the Review line adds a header
  line and changes no behavior the guide states. The refusal and its built-in check are documented in
  `concepts/orchestrated-runs.md`, which the change updated. (docs:claude@claude-sonnet-5-5)
