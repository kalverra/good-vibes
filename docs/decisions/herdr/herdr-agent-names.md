---
id: adr-herdr-agent-names
title: Human agent names for Herdr runs
type: decision
summary: Replace the `gv-<role>-<hash>` naming scheme with readable names shaped as `<change>-<role>-phase<phase>`.
area: herdr
closed: "2026-11-04"
---

# Human agent names for Herdr runs

## Context

Herdr agents created by good-vibes use cryptic names today: a `gv-` prefix, an abbreviated role (`w` or `r1`), and a
short hex hash (e.g. `gv-w-f8e430`, `gv-r1-7a0b54`).

In the Herdr desktop app and CLI, people see these names in tab agent lists, stop reasons, and logs. When running runs
with multiple phases and roles, names like `gv-r1-7a0b54` give no clue which change, role, or phase the agent serves. A
person has to cross-reference logs or panel pills to tell which agent needs attention or what task it is working on.

## Goals and non-goals

**Goals:**

- Name Herdr agents with clear, human-readable names tied to the change, role, and phase (e.g.
  `change-dependencies-reviewer-phase2`).
- Make it immediately clear from Herdr agent lists, CLI commands, and stop notes which role and phase an agent belongs
  to.
- Handle single and multi-reviewer setups cleanly (`reviewer-phase2` when singular, `reviewer-1-phase2` when multiple).

**Success looks like:** in the Herdr desktop app, sub-agents show up as `change-dependencies-worker-phase1`,
`change-dependencies-reviewer-phase1`, and `change-dependencies-reviewer-phase2`, and stop reasons name the same
human-readable agent.

**Non-goals:**

- Changing how the panel matches agents. The panel joins terminals via labels (`gv.run`, `gv.role`, `gv.team`), not by
  name.
- Changing the underlying harness adapter or terminal communication protocol.
- Preserving the legacy `gv-<role>-<hash>` format.

## Decision

Replace the `gv-<role>-<hash>` naming scheme with readable names shaped as `<change>-<role>-phase<phase>`.

When a role is a worker, use `worker`. When there is one reviewer, use `reviewer`. When multiple reviewers exist, number
them (`reviewer-1`, `reviewer-2`). Roles outside regular phases (such as final worker or final reviewer) drop the phase
suffix or use their step name (e.g. `change-dependencies-final-worker`).

This beats opaque hashes because names in Herdr's UI and logs become self-describing. It also beats using role-only
names because agents across changes and phases remain distinct in Herdr tabs and spaces.

## Consequences

Herdr agent names now describe the work instead of a hash: `<change>-<role>-phase<n>`. A single reviewer is `reviewer`,
several are `reviewer-1`, `reviewer-2`, and the final gate uses `final-worker` and `final-reviewer`. Agent lists, focus
commands, stop reasons, and logs now say which change, role, and phase needs attention.

Easier: people can find, focus, and talk about an agent without cross-referencing panel pills or logs. The panel still
joins on `gv.run`, `gv.role`, and `gv.team`, so the naming change did not touch its data path.

Harder: names no longer include the run ID, so two concurrent runs of the same change, role, and phase share a name. The
runner stops a stale live agent before starting a new one, but a finished terminal can still hold the name. Reviewer
numbering also depends on the current lineup, so the orchestrator must refresh the count when a phase changes agents.

We would revisit the integration-round name first: a parallel group's integration turns currently use the sequential
phase namer and can reuse a lane phase's name.

## Alternatives considered

- **Keep the hash and add a readable prefix.** Rejected: names stay noisy and people still need a lookup to tell a role
  from its phase.
- **Use role-only names (`worker`, `reviewer-1`).** Rejected: agents from different changes and phases would collide in
  Herdr tabs and stop notes.
- **Include the run ID in the readable name.** Rejected: names get long and change every run, while the common case is
  one run per change. The accepted trade-off is that concurrent runs of one change share names.
- **Keep the harness/model signature in the name.** Rejected: the same role in the same phase should keep one name. The
  runner stops the old agent and starts the new harness or model under that name instead.
- **Qualify only parallel lane roles with a phase.** Rejected: the proposal's success case needs phase names in
  sequential runs too.
- **Always number the first reviewer (`reviewer-1`) even when alone.** Rejected: a single reviewer reads better as
  `reviewer`, and numbering is only meaningful when several reviewers exist.

## Implementation notes

`agentNameWith` and `rolePrefix` are gone. `agentName(change, role, reviewers)` now formats the name, and
`Runner.Options` carries the reviewer count. `WrapWith` still accepts its old signature argument, but it no longer
affects the name and is marked unused.

Sequential adapters are phase-qualified and re-resolved after `beginPhase`, for the phase after a parallel group, and
for the final gate. The final gate uses a separate namer so its agents have no phase suffix. `Runner.SetReviewers` keeps
reviewer numbering correct when a lineup changes after the runner was built.

The naming table tests live in `internal/runner`; orchestrator helper tests live in `run_internal_test.go` because the
methods are unexported. `run_test.go` covers human agent names in blocked stop reasons. The Herdr runner itself still
has no end-to-end orchestrator test.

Limits a maintainer will hit: concurrent runs of one change share agent names; a finished Herdr terminal with the same
name may need manual cleanup before a fresh agent can run; and integration rounds after a parallel group inherit the
sequential phase name. Herdr caps names at 32 characters, so `agentName` shortens an over-long change slug and tags it
with a four-character hash of the full slug, keeping the role and phase suffix whole
(`tui-implement-view-reviewer-phase1` becomes `tui-impleme-4697-reviewer-phase1`).

## Follow-ups

- Name parallel-group integration turns with a step name (`integration-worker`, `integration-reviewer-N`) or the landed
  phase, so they cannot reuse a lane's agent name.
- Handle a stale non-live Herdr terminal that already holds an agent name before `hc run`, or reintroduce run-ID
  disambiguation if concurrent runs of one change must be supported.
- Remove or repurpose `runner.WrapWith`'s signature argument now that it no longer affects naming.
- Add an end-to-end orchestrator test with a fake `hc` that drives a two-phase run and asserts the `hc run --name` value
  changes at the phase boundary.
