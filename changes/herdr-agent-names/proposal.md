---
slug: herdr-agent-names
status: implementing
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T17:16:08Z"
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
