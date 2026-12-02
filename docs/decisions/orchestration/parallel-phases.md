---
id: adr-parallel-phases
title: Run independent phases in parallel
type: decision
summary: The design marks parallel groups, and the run gives each team its own worktree.
area: orchestration
closed: "2026-11-03"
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

## Consequences

A design can now mark adjacent phases with a `Parallel: <name>` line. With `implement.teams > 1`, a run works those
phases at the same time, each in its own lane worktree and branch. Lanes land in design order through `git merge-tree`,
and the combined tree is verified before the next phase starts. A merge conflict or a red combined verify goes to an
integration round instead of stopping the run. With no group, or with the default `teams = 1`, a run takes the same
steps and sends the same prompts as before. Large changes whose phases share only a finished foundation no longer pay
for every phase back to back.

The binary still owns all bookkeeping. Lanes never share a tree, ticks are undone before a merge and applied again after
it, and each group phase lands as one checkpoint. `status`, `watch`, and the dashboard show lane positions and lane
ticks. `commit` refuses while any group is in flight, and `done` removes leftover lane worktrees and branches.

Harder: a group that is not really independent fails only at landing, after every lane has spent its turns. Shared files
such as registries and `docs/llms.txt` conflict often, and every conflict costs an integration round. `--per task`
history shows a group phase as one commit, because per-task lane trees are not cumulative and cannot be replayed in a
line. Verify commands must be safe to run in several worktrees at once. Two teams also double harness load, and a
provider rate limit shows up as a lane that stops.

Revisit first: how often integration rounds run in real use. If generated files cause most conflicts, regenerate them
after the merge instead of merging them.

## Alternatives considered

- **Detect independence automatically.** Rejected: whether two phases can run at once is a judgment about the code. The
  planner declares the group; the merge and the combined verify prove it.
- **Make each phase list the files it may touch.** Rejected: agents often need a shared file, such as a registry or a
  docs index. A hard file fence would stop good work for a false alarm.
- **Run every team in one worktree.** Rejected: it saves merge work, but every verify and every reviewer reset would see
  another team's half-done edits.
- **Mark a group with a heading suffix, such as `[parallel]`.** Rejected: the phase name flows into prompts, commits,
  and the dashboard, and every reader would need to strip the tag.
- **Land each lane as soon as it finishes.** Rejected: it finds conflicts earlier, but landing order would depend on
  timing and replays would differ between runs. Design order keeps history the same every time.
- **Cherry-pick each lane task onto the run branch.** Rejected: it keeps per-task commits, but turns one conflict into
  many and shows reviewers diffs no lane ever saw.
- **Run the first lane in the run worktree.** Rejected: it saves one worktree but makes landing asymmetric and resume
  harder.
- **Keep a sequential run's `state.json` byte-identical.** Dropped after phase 6: routing state through about twenty
  lane getter and setter pairs caused a resume bug. A shared `Cursor` embedded in `Run` and `LaneState` keeps the same
  fields but changes their order.

## Implementation notes

- The plan branched lanes from the last checkpoint, or from the run's base commit before the first checkpoint. That base
  commit lacks the change folder when it is uncommitted on the main tree, which is the usual case. A group at the run's
  first phase then stopped with "change not found". Lanes now branch from a snapshot of the run worktree.
- An integration checkpoint is filed under the phase it resolves: the conflicted phase for an early conflict, and the
  group's last phase for a combined verify failure. Filing everything under the last phase broke `--per phase` order.
- Group state grew `Integrating` and `Problem` so a stopped integration resumes the same problem instead of landing the
  group again. Each problem gets its own `max_rounds` budget, and a resume gets a fresh one, as tasks do.
- Each landing first resets the run worktree to the last landed tree, so a crash mid-landing replays that landing
  instead of merging on top of conflict markers.
- Integration always reviews with task scope, even under `review_cadence = "phase"`: the lanes' phase reviews already
  ran, so the integration diff is all that is left to check.
- Lane events carry a 1-based lane number, because the phase alone cannot tell a lane event from a run-level one.
- The sibling off-limits rule goes only to group lanes. Early versions also sent it to `teams = 1` runs, which told a
  worker that finished phases were "running elsewhere".
- The `rumdl --fix` pre-commit hook reflows Markdown prompt templates. It merged the integration template's `{{if}}` and
  `{{range}}` lines into paragraphs. Prompt templates now keep each block on its own lines and build list lines in Go.
- The `e2e-smoke` fixture's phases depended on each other, so they could not run in a group. Phase 2 now writes its own
  file.
- Limits: groups need git 2.40 or newer for `merge-tree --merge-base`. `implement.teams` is read from config on each
  invocation, not saved in run settings. `done` deletes lane branches even when unmerged. `watch` and the dashboard show
  running lanes only. Group names match exactly and are case-sensitive.

## Follow-ups

- Run the `e2e-smoke` change with a real harness and `implement.teams = 2`. Confirm two lane rows in `watch`, then
  `commit --merge`, and check that `git log` shows one commit per group phase.
- Regenerate known generated files, starting with `docs/llms.txt`, after a lane lands instead of three-way merging them,
  if integration rounds show they cause most conflicts.
- Add a check that every embedded prompt template is unchanged by `rumdl check --fix`, so the pre-commit hook cannot
  silently break a template again.
- Save `implement.teams` in `RunSettings`, so a resume runs a group the run has not reached yet with the same team count
  it started with.
