---
slug: herdr-panel-redesign
status: implementing
created: "2026-11-03"
---

# Redesign the Herdr panel for phase progress and parallel runs

## Context

The Herdr app panel shows a project's active changes and the selected change's latest run, but the view is hard to scan
and breaks down on real multi-phase and parallel runs:

1. **Static status hides the plan.** Every change row draws a single flat progress bar (`38/115`) and two bare status
   words (`stopped` and `implementing`) on the same line. Even though the status feed already carries per-phase task
   counts and titles, the panel ignores them. A person cannot see how many phases a change has, which phases are
   finished, or what is queued next without opening the design file.
2. **Parallel runs flood the screen with duplicate agent rows.** An 8-phase parallel group renders 16 stacked agent rows
   under a generic `Team` heading, repeating full provider and model paths (such as
   `fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017`) on every row. Queued phases that have not started
   still take two rows of `not running` each, pushing controls off the bottom of the panel.
3. **Parallel lanes have no per-phase progress.** The top of the run card shows only a single phase and task, even when
   six phases are running at once. The status feed drops the per-lane state that `watch` already loads, so the panel
   cannot show which task or round each parallel phase is on, or which lane worktree is still active.
4. **Stopped runs bury the cause and the recovery action.** A blocked agent dumps a raw nested error chain at the top of
   the card while the **Resume** button sits at the very bottom beneath the team list. In parallel groups, the blocked
   role carries a phase suffix (`reviewer-1-p5`), which fails to match the base role slot, so the blocked agent row does
   not even highlight as `needs you`.
5. **Buttons pile up at the bottom.** Nine `Worktree` buttons and four document and run buttons crowd the bottom of the
   card, detached from the change header, the review verdict, and the phase lanes they belong to.

## Goals and non-goals

**Goals:**

- Show phase-level progress in the changes list and the selected change view: a segmented phase bar on each change row,
  and a collapsible phase checklist on the selected change that folds completed and queued phase ranges.
- Carry per-lane status in the status feed so parallel runs show each active phase's name, current task, round, and
  worktree state instead of a single phase header.
- Replace the repetitive team list and bottom worktree bar with compact phase lane cards that pair each phase's progress
  and worktree button with clickable agent pills, collapsing unstarted phases and deduplicating shared model names.
- Surface a top-of-card alert banner when a run stops or blocks, with a clean summary of why it stopped, a direct peek
  action for the blocked agent (including parallel lane agents), and the **Resume** button right in the banner.
- Place document and worktree actions in context: **Design** and **Handoff** on the change header, **Review** on the
  review status pill, and lane worktree buttons on their own phase rows.

**Success looks like:** a person looking at an 11-phase parallel run in the Herdr panel can see at a glance which phases
are done, what each active phase is working on, and which agent needs attention, and can peek and resume from the top of
the card without scrolling past 16 rows of repeated model strings.

**Non-goals:**

- Changing the terminal TUI dashboard or `good-vibes watch`.
- Changing how the orchestrator schedules phases, runs agents, or manages worktrees.
- Adding proposal acceptance or change close-out actions to the panel.
- Parsing run files or markdown directly in the panel; the binary's status feed stays the single source of truth.

## Decision

Redesign the Herdr panel around phases and lanes, and extend the status feed to include the per-lane state that the
binary already computes for `watch`.

For static status, each row in the changes list gets a distinct lifecycle badge and a segmented phase bar where each
phase is a proportional segment colored by completion. Selecting a change opens its plan summary: completed phase ranges
and queued tail phases fold into single summary lines, while active phases stay visible, and the **Design** and
**Handoff** buttons sit in the change header.

For run progress, the run card leads with an alert banner whenever the run is stopped or waiting on an agent, pairing a
cleaned-up stop reason with **Peek** and **Resume** actions at the top of the card and fixing parallel-lane role
matching so blocked lane agents highlight properly. Below that, a compact telemetry strip groups elapsed time, spend,
branch, the main worktree button, and status pills for the round, verify result, and clickable review verdict. The flat
`Team` list and bottom `Worktree pN` row are replaced by phase lane rows: each active phase shows its task progress, its
inline worktree action, and compact clickable agent pills (`Worker`, `Reviewer 1`), while the shared model lineup is
shown once with provider prefixes stripped and unstarted phases collapse into a single summary line.

This beats keeping the flat role list with minor styling tweaks, because a parallel run is organized by phase lanes, not
by a flat roster of 16 agents. Extending the feed with per-lane state keeps all run logic in the binary while giving the
panel everything it needs to render both single-phase and parallel runs cleanly.
