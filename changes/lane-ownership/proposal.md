---
slug: lane-ownership
status: designed
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:01:24Z"
depends_on:
    - resume-plan
---

# Let every lane own its tree, roles, and adapters

## Context

The orchestrator runs each phase through a lane. A lane in a parallel group has its own worktree, roles, harness
adapters, and saved state. The plain sequential lane has none of its own. It borrows them from the run. So most lane
methods first ask "am I a group lane?" and fall back to the run's fields when not. The lane code asks that 16 times. The
run keeps copies of the worktree, worker, reviewers, and turn budget mainly so the sequential lane can borrow them.

Anyone changing lane behavior has to follow both paths, and a fix that only touches one path breaks the other.

The orchestrator tests have a related problem. The fake harness works out which turn it is serving by matching prompt
text, such as review or phase-finish headings. It makes 26 of these checks, even though each request already says which
role it is for. Editing a prompt template can break tests that have nothing to do with prompts.

## Goals and non-goals

**Goals:**

- Every lane, sequential or grouped, holds its own worktree, roles, and adapters, set when the lane is built.
- The only difference left between the two kinds of lane is where the lane saves its progress.
- The test fake picks its reply by request role, not by prompt text.

**Success looks like:** the lane code no longer branches on group membership outside saving progress, and editing a
prompt heading breaks only prompt tests.

**Non-goals:**

- Changing run behavior, prompts, scheduling, or landing. The `parallel-phases` decision still holds: a phase runs the
  same steps and prompts with or without a group.
- Changing the `state.json` layout.

## Decision

The run builds every lane with its own worktree, roles, and adapters. A sequential lane gets the run's values, and a
group lane gets its own. Lane methods read their own fields and stop falling back to the run. Saving progress stays the
one place that differs: a sequential lane writes to the run record and a group lane writes to its lane record. The run
drops the fields it kept only for borrowing.

In the same change, the test fake matches on the request's role and phase instead of on prompt text, so the tests follow
the contract the harness seam already has.

This beats a lane interface with two implementations. The two lanes share almost all their behavior and differ only in
where they save, so two implementations would copy the shared steps. One lane type with a small difference in saving
keeps the shared behavior in one place.
