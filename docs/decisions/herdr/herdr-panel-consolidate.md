---
id: adr-herdr-panel-consolidate
title: Consolidate the Herdr panel and add run, phase, and agent telemetry
type: decision
summary: Unify the Herdr panel into one change-and-run view, and extend run state and the status feed with rolled-up timing, token, and cost telemetry at the run, phase, and agent levels.
area: herdr
closed: "2026-11-04"
---

# Consolidate the Herdr panel and add run, phase, and agent telemetry

## Context

The Herdr panel tracks phase and lane progress, but real multi-phase runs expose five problems with duplicated data,
visual clutter, and missing telemetry:

1. **Duplicate cards split the view.** Selecting a change stacks three views that repeat the same data: the change
   picker row at the top (`fix-security-audit-2`, `running`, `implementing`, title, segmented bar), a separate plan card
   with the same title, slug, `implementing` badge, and a phase checklist, and a separate `Run` card below that lists
   active phases a second time. When there is only one change in the project, the picker row is pure duplication.
2. **Broken phase folding.** The plan checklist only folds phases that sit before the first active phase or after the
   last active phase. In a 35-phase run where Phase 14 is still `2/3` and Phases 16–19 are active in parallel, completed
   Phases 1–13 and Phase 15 stay fully expanded as 14 individual rows, pushing the actual run state below the fold.
3. **Confusing lane ordering and status.** Active parallel lane cards sort by status rank (`working` before `idle`)
   rather than phase number, scrambling the sequence (`Phase 14`, `Phase 16`, `Phase 17`, `Phase 12`, `Phase 13`). Done
   lanes that are waiting to land in design order (such as Phases 12 and 13 at `3/3`) still appear as active lane cards
   with stale `Worker working` pills instead of folding into the completed plan.
4. **Repetitive badge noise.** Every agent pill renders its own nested `pin` or `pinned` button (`Worker working pinned`
   repeated 10 times across 5 lanes). Every lane repeats a `Worktree` button alongside the main run's `Worktree` button.
   Phase titles repeat `Phase N: Phase N:` when the heading already starts with `Phase`, and the run card shows one
   global `verify passed` and `review approve` pill as if it applied to all parallel lanes.
5. **Missing token, cost, and timing telemetry.** The run header shows only wall-clock time (`27h 45m`, which counts
   overnight pauses between first and last save) and total spend (`$0.95`). Although checkpoints already record active
   duration, cost, and input/output/cache tokens per task, the status feed drops token counts and per-phase rollups, and
   the orchestrator does not persist per-agent breakdowns or live in-flight turn metrics. A person cannot see how long
   each phase or agent took, how many tokens they used, or what each cost.

## Goals and non-goals

**Goals:**

- Merge the change selector, phase plan, and run details into a single unified view that eliminates duplicate titles,
  slugs, status badges, and phase lists.
- Fold all completed phases into compact summary rows regardless of where active phases sit, and expand active phases
  inline into their lane cards in phase order so each phase appears once.
- Record and expose active duration, input/output/cached tokens, and USD cost for the total run, each phase (completed
  and in-flight), and each agent role.
- Clean up visual hierarchy and badge clutter: replace nested `pin`/`pinned` sub-buttons, quiet down worktree links,
  strip duplicate `Phase N:` prefixes, and move verify and review status onto the phase lanes they belong to.

**Success looks like:** on a 35-phase parallel run, a person sees one clean card with a single header, run-wide active
time, tokens, and cost, collapsed summaries for completed and queued phases, and in-order active phase cards that show
their own task progress, timing, tokens, spend, and quiet agent status pills.

**Non-goals:**

- Changing the terminal TUI dashboard or `good-vibes watch`.
- Changing how the orchestrator schedules phases, runs harnesses, or lands worktrees.
- Adding token or cost estimation for harnesses that do not report usage.

## Decision

Unify the Herdr panel into one change-and-run view, and extend run state and the status feed with rolled-up timing,
token, and cost telemetry at the run, phase, and agent levels.

Instead of stacking a change list card, a static plan card, and a separate run card, the panel renders a single unified
card for the active change (using a compact switcher bar only when a project has multiple active changes). The card
header pairs the change title, slug, lifecycle state, and document actions (**Design**, **Handoff**) with a telemetry
bar showing the branch, main worktree action, and total run metrics (active duration alongside wall-clock elapsed time,
input/output token counts, and total spend). Below the header, the phase list and run lanes merge into one ordered
stream: any contiguous run of completed phases folds into a single clickable summary line showing its aggregate tasks,
duration, tokens, and cost; each active or blocked phase renders inline as a rich phase card in phase-number order; and
unstarted tail phases fold into one queued summary line. Done parallel lanes that have finished their tasks fold into
the completed summary (with a quiet `unlanded` indicator until merged) instead of lingering as active cards. Inside each
active phase card, the header shows the deduplicated phase title, task fraction, round, phase-level timing, tokens,
cost, verify/review state, and a quiet worktree action, while agent pills show role, status dot, active time, tokens,
and cost—treating the pill's border or a subtle icon as the pin indicator rather than nesting a `pinned` text button on
every pill.

To power the telemetry, the orchestrator records per-agent usage (active duration, input/output/cached tokens, and cost)
alongside task checkpoints and flushes live in-flight turn metrics as usage events arrive. The status feed aggregates
these numbers for the total run, each phase, and each agent slot so the panel remains a pure renderer of `status --json`
and live Herdr terminal state. This beats computing rollups in the panel by parsing logs or checkpoints directly,
because the Go binary already owns usage accounting for `summary.md` and the terminal dashboard, and extending the feed
keeps one consistent source of truth across all surfaces.

## Consequences

- Following parallel runs in Herdr is simpler. One unified card replaces three separate views, in-order phase streaming
  folds finished and queued phases, and active phases show inline progress.
- Telemetry is visible everywhere. Live in-flight and checkpointed turn duration, token counts, and cost are available
  at run, phase, lane, and agent levels across the panel and `status --json`.
- Per-lane review verdicts and verify states show directly on their lane rather than hiding parallel results under a
  single global pill.
- Usage aggregation logic is more complex. Checkpoints, unlanded lane checkpoints, and live in-flight windows must be
  combined without double counting.
- Role names on `Run.Roles` aggregate globally across all phases; consumers must read `Lane.Roles` or `Phase.Roles` for
  specific agent slots.
- We would revisit the duplicate **Resume** button (present in both the header and alert banner) and the fact that
  expanded fold state in the panel resets when reopening the view.

## Alternatives considered

- **Computing rollups in the JavaScript panel:** Rejected because the Go binary already owns usage tracking for
  summaries and terminal dashboards. Keeping rollups in the status feed keeps all surfaces consistent.
- **Sorting lanes by status rank:** Rejected because sorting by status scrambled phase order during parallel execution.
  Sorting strictly by ascending phase number keeps the sequence clear.
- **Keeping completed unlanded lanes expanded as active cards:** Rejected because lanes waiting to land cluttered the
  active view with stale working indicators. Folding them into completed summaries with an `unlanded` tag keeps the
  active view focused.
- **Adding token and cost estimation for harnesses that lack narrators:** Rejected because estimated numbers mislead
  users. Only real stream usage is captured.

## Implementation notes

- Older checkpoint runs lack `Roles` maps and `InFlight` cursors; feed rollups fall back to checkpoint-level aggregate
  duration, cost, and tokens.
- `InFlight` duration measures the sum of completed turn runtimes within the open task, whereas checkpoint `DurationMS`
  measures wall-clock time from task start to approval.
- Handoff reviewer turns run after the handoff task window closes, so their usage is not attributed to handoff
  checkpoints.
- The Herdr panel mod has automated syntax and embed checks (`herdr-app check`), but lacks browser/layout automated
  tests; visual layout and text wrapping require manual validation.

## Follow-ups

- Deduplicate the **Resume** button between the panel header and the alert banner.
- Persist expanded phase summary state in the Herdr panel across panel switches.
- Attribute handoff reviewer turns to handoff checkpoints in `internal/orchestrate`.
- Add telemetry rollups to `good-vibes watch` and the terminal TUI dashboard to match the feed and panel.
