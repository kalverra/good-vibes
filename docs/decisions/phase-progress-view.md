---
id: adr-phase-progress-view
title: Show phase and task progress in the live run view
type: decision
summary: Give the dashboard the design's phase and task plan up front, then keep it current from the run events it already receives.
area: tui
closed: "2026-11-03"
---

# Show phase and task progress in the live run view

## Context

The live `implement` dashboard shows the current phase name, the current task number, the round, and the task text in
its header. Below that are the worker-to-approved pipeline and one card per agent. The header is the only place the plan
appears.

That leaves out the shape of the run. A person cannot tell what the current phase is trying to finish, how many of its
tasks are done, what task comes next, or how many phases remain. They cannot tell whether the run is one task from a
handoff or just starting a long phase. To answer those questions they have to leave the dashboard and run `watch` or
`implement --print` in another terminal.

The header also gives no sense of what a task or a phase costs. Agent cards show spend per agent across the whole run,
so the cost of the current task is not visible. When a task finishes, its duration and cost disappear with it. That
makes it hard to see which tasks are slow or expensive while the run is still going, and there is no phase-level total
to compare against.

## Goals and non-goals

Turn the top of the dashboard into a compact run plan: the phases in order, with finished phases collapsed, the current
phase expanded to its tasks, and future phases listed by name. Each task in the current phase shows whether it is done,
running, or waiting. The running task shows its round and live time and cost. Finished tasks show the time and cost they
took. Each phase line also carries the phase's total spend and time, so finished and current phases can be compared at a
glance. The pipeline, agent cards, and activity feed stay where they are.

Success means a person can look at the top of the screen and answer: what phase am I in, how far through it am I, what
is next, what has this task cost so far, and what has the phase cost in total. A resumed run shows the same plan and the
same completed task and phase totals.

Non-goals:

- Adding controls to the plan. The dashboard stays read-only except for the existing attach keys.
- Replacing the pipeline, the agent cards, or the activity feed.
- Rebuilding `watch`, the start screen, or `--print` around this view.
- Promising exact historical numbers that an older run never recorded.
- Changing how the loop picks tasks, verifies, reviews, or checkpoints.
- Making `--ui plain` output show the plan.

## Decision

Give the dashboard the design's phase and task plan up front, then keep it current from the run events it already
receives. The plan becomes the first block under the title. A finished phase folds to one line with its task count,
total spend, and total time. The current phase opens into a task list under the same totals, with the time and spend
still counting up. Future phases stay one line each. A task is complete, running, or waiting. A long phase shows a
window around the current task and says how many tasks are hidden on each side, so the rest of the frame still fits on a
small terminal.

Time and spend are tallied per task from the existing task and usage events. The live task adds its elapsed time up to
the current moment. A phase total is the sum of its task totals, so the numbers on a phase line always add up to the
lines under it and a phase total grows as its running task grows. When a task is approved, its duration and spend are
saved with its checkpoint in the run record, so a resume can show the same completed task and phase totals. A task from
an older run that has no saved total shows as complete with no time or cost rather than a made-up number.

This beats the obvious alternatives. A second terminal on `watch` answers some of the questions but is not the screen
the person is already watching. Showing only the current phase loses the sense of place that the request asks for.
Rendering the raw design checkbox list is noisy and does not tie tasks to the run's live state. Adding a web view is far
more work than the problem needs.

The round count stays on the running task line, so a retry is visible where it happens rather than only in the header.
The header can then give its space to the plan.

## Consequences

The top of the dashboard now shows the run's shape: past phases folded to one line, the current phase opened into tasks,
and future phases by name. Each task shows complete, working, or waiting, and the working task carries its round. Task
and phase lines carry time and spend, so a person can see which task or phase is slow or expensive without leaving the
dashboard or running `watch` in another terminal.

Approved tasks save their duration and spend in the checkpoint. A resumed run shows the same totals for finished tasks
and phases without replaying the old turns. Tasks from runs recorded before this change show as complete with no totals
rather than a guess. Long plans window around the current position, so a small terminal still shows the pipeline and
stop reason.

The cost is a busier frame and a larger event payload. Every event now carries the plan slice header; the plan itself is
shared and immutable after it is built. In-flight time and spend are process-local: a task stopped mid-flight starts its
clock and spend over on resume, so its persisted total covers only the work after the resume.

The dashboard's live task time and the checkpoint's saved time can differ by a few milliseconds because they read
different clocks. The live value wins while the run is displayed.

## Alternatives considered

- **Tell the person to run `watch` in a second terminal.** Rejected: it answers some questions but is not the screen
  they are already watching.
- **Show only the current phase.** Rejected: it loses the sense of where the run is in the whole change.
- **Render the raw design checkbox list.** Rejected: it is noisy and does not tie tasks to the run's live state.
- **Add a web view.** Rejected: far more work than the problem needs, and the terminal dashboard already exists.
- **Persist an in-flight task clock.** Rejected: it would add resume state for an already approximate number and would
  count stopped time as work time.
- **Read the design in the dashboard.** Rejected: the runner already parses the TODO and owns the run record. Putting
  the plan on the event stream keeps one source of truth and lets a design edit show up on the next loop pass.

## Implementation notes

- The runner refreshes the plan after setup validation, on every loop pass, and after an approval rewrites the design.
  `observe` attaches the cached plan to every event.
- Task totals live behind a mutex because reviewer usage arrives from parallel turns. `beginTask` starts the clock,
  `addTaskUsage` adds deltas, and `approve` writes the totals into the checkpoint before clearing them.
- Handoff usage is not counted toward a task: the task totals are cleared before the handoff turn runs.
- A stop freezes the live task clock without marking the task complete. The renderer labels it `! stopped`.
- The plan prefers a local task stat while the run is live, then the checkpoint totals from the plan. That is why a
  resumed plan and a live plan can differ by small amounts.
- Plan cost uses two decimals at a cent or more and four for very small spends. Agent cards keep their existing three-
  and four-decimal format, so the same number can look different in the two places.
- Adding the plan pushed `orchestrate.Start` over the `gocyclo` limit. The claim, resume, and new-run branches moved
  into `claimRun`, `resumeRun`, and `newRun` with no behavior change.
- `EventApproved` already carries the ticked task because the plan is rebuilt from the design body after approval.

## Follow-ups

- Unify the cost formatter used by the plan and the agent cards so one spend value renders the same way everywhere.
- Consider persisting in-flight task time and spend across a stop if people start comparing stopped runs by cost.
- Decide whether `watch` should show the same plan and task totals instead of only the current position.
