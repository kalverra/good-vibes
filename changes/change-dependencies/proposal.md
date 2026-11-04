---
slug: change-dependencies
status: implementing
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:05:51Z"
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
