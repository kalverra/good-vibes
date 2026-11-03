---
slug: parallel-phases
status: implementing
created: "2026-11-03"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-03T13:27:58Z"
---

# Run independent phases in parallel

## Context

An orchestrated run works one task at a time in one worktree. Each phase waits for the one before it, even when the two
touch unrelated parts of the code. A large change with five phases, where three of them only share a finished
foundation, still takes the time of all five back to back. Most of that time is spent waiting on harness turns, not on
the machine.

The design already knows the order of the work, but it has no way to say "these phases do not depend on each other." So
the run cannot use that knowledge, and a person who wants speed has to split the change by hand and run several changes
at once.

Running phases at the same time raises two problems:

1. **Teams would overwrite each other.** Today one worktree holds the run, and the binary ticks boxes in that worktree's
   `design.md`, writes checkpoints, and resets anything an agent should not have changed. Two workers in one tree would
   see each other's half-done edits, break each other's verify runs, and trip each other's resets.
2. **Nobody proves the phases are independent.** Whether two phases can run at once is a judgment about the code. The
   planner, human or agent, makes it when writing the design. If the judgment is wrong, the problem shows up only when
   the work is combined.

## Goals and non-goals

**Goals:**

- A design can mark a set of phases as a parallel group. Phases in a group depend only on phases before the group, not
  on each other.
- A run works the phases of a group at the same time, up to a configured number of teams. A team is one worker and its
  reviewers on one phase, running the same loop as today.
- Teams never share a working tree. Each one sees only its own edits and the work that came before the group.
- The run combines a group's work before the next phase starts, and verifies the combined result. A conflict or a failed
  verify is caught there, not later.
- With no parallel group, or with the team count set to one, a run behaves exactly as it does today.
- Resume, status, and the dashboard keep working with more than one active phase.

**Non-goals:**

- Detecting independence automatically. The design declares it; the run checks the outcome.
- Running tasks inside one phase in parallel. A phase stays a sequence of tasks.
- Running separate changes in parallel. That already works with separate runs.
- Smart conflict resolution beyond one worker fix pass. A conflict that the fix pass cannot clear stops the run.

## Decision

The design marks parallel groups, and the run gives each team its own worktree. When a group starts, every team branches
from the same checkpoint: the end of the last phase before the group. Each team runs today's loop on its phase, in its
own tree, with its own checkpoints and handoff. When every team in the group has finished, the binary merges the team
branches into the change's main run branch in design order and runs verify on the result. A clean merge with green
verify becomes the group's checkpoint, and the run moves on. A merge conflict or a red verify goes to one worker
integration turn, with the conflict or failure as feedback, followed by verify and review like any task. If that still
fails after the round limit, the run stops with a reason, as it does today.

The binary keeps owning bookkeeping, and keeps it out of team trees where it could collide. Teams do not tick boxes in a
shared `design.md` or write to shared run state; the binary records each team's progress in run state and applies the
ticks to the main run tree as each group lands. Each phase already has its own handoff file, so handoffs merge without
conflict. Team count is a plain run setting with a default of one, so parallel work is opt-in.

Independence is the planner's call, backed by checks that are cheap and certain. `good-vibes check` rejects a group that
is malformed, for example a group with only one phase or a group whose phases are not next to each other. The design
skill teaches when a group is safe: phases that touch separate areas of the code, after the shared foundation lands. The
merge and the combined verify are the real proof. We rejected asking the design to list each phase's files and enforcing
them. Agents often need to touch a shared file, such as a registry or a docs index, and a hard file fence would stop
good work for a false alarm. We also rejected running every team in one tree, which saves merge work but makes every
verify and every reviewer reset unreliable.
