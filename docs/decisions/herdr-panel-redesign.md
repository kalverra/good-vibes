---
id: adr-herdr-panel-redesign
title: Redesign the Herdr panel for phase progress and parallel runs
type: decision
summary: Redesign the Herdr panel around phases and lanes, and extend the status feed to include the per-lane state that the binary already computes for `watch`.
area: herdr
closed: "2026-11-03"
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

## Consequences

- **What got easier:**
  - Tracking phase progress is direct. Change rows show a segmented bar colored by completion, and the selected change
    shows a plan checklist that folds completed and queued phases.
  - Following parallel runs is clean. Compact phase lane cards show phase names, task progress, rounds, task text, and
    inline worktree buttons instead of sixteen stacked agent rows.
  - Model lineup is shown once with provider prefixes stripped, avoiding screen-filling model paths.
  - Diagnosing and resuming stopped runs is fast. The top alert banner cleans error chains, links directly to the
    blocked agent via Peek, and houses the Resume button.
  - Document and worktree actions sit in context: Design and Handoff in the change header, Review on the review pill,
    and lane worktree buttons on active phase rows.
- **What got harder:**
  - The Herdr mod depends on `run.lanes` from the status feed and the `role-p<phase>` naming scheme. Changes to
    orchestrator lane modeling must keep the feed and mod in sync.
- **What we would revisit:**
  - Displaying per-lane verify status on each lane card rather than relying solely on the run HUD pill.
  - The queued-lane folding heuristic (no live terminal, zero tasks done, round at most 1). Check if stalled zero-task
    lanes need an explicit paused state instead of folding.

## Alternatives considered

- **Keep the flat agent list with minor styling tweaks:**
  - Rejected because parallel runs are organized around phase lanes. Repeating model paths across sixteen agent rows
    pushed run actions off screen.
- **Parse design markdown or run state directly in the Herdr mod:**
  - Rejected to preserve the boundary where the Go binary owns run and phase logic. The JSON status feed remains the
    single source of truth.
- **Keep all run and document buttons clustered at the bottom:**
  - Rejected because buttons were detached from the elements they acted on. Placing them in the header, review pill,
    alert banner, and lane rows makes them contextual.
- **Mutate the shared test fixtures to cover lane verification:**
  - Rejected to avoid modifying shared fixture data used by unrelated tests. Dynamic cursor overrides in unit tests
    covered the edge cases instead.

## Implementation notes

- Automated validation through `herdr-app check` only verifies mod syntax and exports. Visual layout, wrapping on narrow
  widths, and live terminal interaction still require manual checks in the Herdr desktop app.
- A live blocked run shows the alert banner and Peek action right away, but the Resume button only appears once the
  orchestrator saves the stopped state.
- In parallel runs, `run.pending` uses the qualified `role-p<phase>` format (e.g., `reviewer-1-p5`), whereas
  `lane.pending` holds the base role name.
- When a change has no phases in its design, the plan card displays "No phases in the design yet." instead of hiding the
  card.
- Landed lane worktrees clear to `""` in the feed once landed, which removes their worktree buttons from the UI.

## Follow-ups

- Add per-lane verify indicators to lane cards if parallel phases have different verification outcomes.
- Add headless layout or snapshot tests for Herdr mods if Herdr exposes rendering test hooks.
