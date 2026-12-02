---
id: adr-change-dependencies
title: Let a change depend on other changes
type: decision
summary: Add an optional `depends_on` list of change slugs to proposal front matter.
area: changes
closed: "2026-11-04"
---

# Let a change depend on other changes

## Context

Changes often build on each other. The five changes from the latest architecture review form a chain: `run-view` needs
`usage-rollup`, `tui-run-view` needs both, and `lane-ownership` should land after `resume-plan`. Today that order lives
only in prose inside each proposal and design. Nothing stops `good-vibes implement run-view` from starting before
`usage-rollup` is done. The run would then build on types that do not exist yet, fail partway, and waste harness turns
and money before a person notices.

A person can track the order by hand, but agents read the order from the same prose and can miss it. Front matter
already holds the facts the binary acts on, such as status and acceptance, so the order belongs there too.

## Goals and non-goals

**Goals:**

- A proposal can list the changes it depends on in its front matter.
- `good-vibes implement` refuses to start or resume a change while any change it depends on is not done, and the error
  names each unfinished dependency and its status.
- `good-vibes check` reports a dependency on a slug that is neither an active change nor a closed one, and reports
  cycles.
- `good-vibes status` shows which changes are waiting on others.

**Success looks like:** with `run-view` depending on `usage-rollup`, `good-vibes implement run-view` stops before any
harness turn and says that `usage-rollup` is still `designed`. Once `usage-rollup` is closed with `good-vibes done`, the
same command starts.

**Non-goals:**

- Blocking proposal, acceptance, or design. Designing a chain of changes at the same time is useful. Only implementing
  out of order is harmful.
- Running dependent changes for the person, in order or in parallel.
- An override flag. A person who wants to skip the gate edits the front matter, which leaves a visible record.
- Dependencies between phases inside one change. Parallel groups already cover that.

## Decision

Add an optional `depends_on` list of change slugs to proposal front matter. The key is snake case to match `accepted_by`
and the other existing keys. A dependency counts as met when that change is done: its change folder is gone and its ADR
exists in `docs/decisions/`, or its proposal status is `done`. Any other state, including `implementing`, is not met,
because a half-built dependency is the failure this change prevents.

The implement command checks dependencies next to the acceptance gate it already has, before it creates a worktree or
starts a harness. Resume goes through the same gate, so a dependency reopened or never finished still blocks. `check`
validates the list across all changes so a typo or cycle fails early. `status` shows waiting changes, so the order is
visible without opening each proposal.

This beats keeping the order in prose because the binary, not the reader, enforces it. It also beats a separate
dependency file or a list in the design, because proposal front matter already holds the status and acceptance facts
that gate implementation, and a person sets the order when they accept the change.

## Consequences

- Dependent changes cannot accidentally run out of order. `good-vibes implement` halts before harness calls or worktree
  setup if any dependency is unfinished.
- Dependency chains are visible across commands. `good-vibes status` marks waiting changes with `(waiting)` and lists
  dependencies in order. `good-vibes check` reports broken references and cycles.
- Multi-change plans can be drafted together. `good-vibes propose --depends-on` documents prerequisites up front without
  blocking proposal, acceptance, or design phases.
- Changes cannot be implemented out of order without explicitly editing proposal front matter.
- Resumes must evaluate dependencies against the main tree. If a dependency closes on main while an orchestrated
  worktree is active, reading the worktree would falsely treat the dependency as open.
- We would revisit the lack of dependency and waiting state in the Herdr panel and status JSON feed.

## Alternatives considered

- **Recording dependencies in design markdown or separate config files:** Rejected because proposal front matter already
  holds lifecycle facts such as status and acceptance that gate implementation.
- **A CLI bypass flag like `--skip-dependencies`:** Rejected because editing front matter creates an explicit, tracked
  record of why a prerequisite was bypassed.
- **Blocking proposal or design phases for dependent changes:** Rejected because designing multiple related changes at
  the same time is helpful; only out-of-order execution wastes harness turns and money.
- **Automatic scheduling of dependent changes:** Rejected to keep the orchestrator focused on running one change at a
  time rather than building a multi-change job scheduler.

## Implementation notes

- `CheckDependencies` and `UnmetDependencies` must always receive the main project directory. A run worktree can lag
  behind main and show closed changes as still open.
- An active change marked `status: done` counts as met even before `good-vibes done` deletes the directory and writes
  the ADR.
- Missing ADR directory configuration causes closed dependencies to read as missing, matching `good-vibes done` refusing
  to run without a `decision` doc type.
- Cycle error messages report paths starting at the change being checked (such as `a -> b -> a`).

## Follow-ups

- Surface dependencies and waiting indicators in the Herdr panel and `status --json` feed.
- Add dependency graph visualization to the terminal TUI dashboard.
