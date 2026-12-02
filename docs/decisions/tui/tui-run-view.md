---
id: adr-tui-run-view
title: Render the TUI dashboard from the run view
type: decision
summary: The orchestrator sends a small event each time it saves run state.
area: tui
closed: "2026-11-05"
---

# Render the TUI dashboard from the run view

## Context

The terminal dashboard shown during `good-vibes implement` builds its own idea of run progress from the event stream. It
does not use run state:

- It marks a task done when its phase number is lower than the current phase. That is wrong in a parallel group, where
  later phases can finish before earlier ones.
- It works out run cost with two fallbacks, first plan stats and then agent cards.
- Its phase totals mix live counts from events with saved totals from the plan.

The orchestrator already sends a plan in its events, but that plan carries only time and cost. It has no tokens, roles,
or lane progress, so the dashboard rebuilds them. The dashboard tests build 83 events by hand to drive that state.

## Goals and non-goals

**Goals:**

- The dashboard shows the same progress, phase states, and spend as `status`, `watch`, and the Herdr panel.
- The dashboard renders state it receives instead of working it out from events.
- Dashboard tests check rendering from a given view.

**Success looks like:** during a parallel group, the dashboard marks the same tasks and phases done as the panel, and
its run and phase spend match `status --json`.

**Non-goals:**

- Changing the dashboard's layout, modes, or keys.
- Removing live log lines and agent activity from events. Those stay event-driven.

## Decision

The orchestrator sends a small event each time it saves run state. The dashboard then loads the run view from
`run-view`, keeps the latest one, and renders progress, phase state, and spend from it. The event is a trigger rather
than the view itself, because the orchestrator cannot depend on the run view module without an import cycle. Events
still drive what is truly live: log lines, agent activity, and turn timers.

This beats teaching the dashboard the same rules, because a fifth copy of the progress rules would drift like the first
four. The `herdr-panel-consolidate` decision kept the TUI out of scope for that change only, so it does not block this
one.

## Consequences

The dashboard now renders progress, phase state, task done state, and spend from the same run view as `status`, `watch`,
and the Herdr panel, so a parallel group no longer shows later phases as unfinished. The orchestrator sends a small
state trigger after each save instead of rebuilding a plan on every event, which makes events cheaper and removes the
second progress implementation. The cost is one disk read per save burst and a progress lag of at most one save; the
pipeline animation and agent cards still move on the event stream. If that lag or the read cost matters later, the save
trigger is the place to batch or throttle.

## Alternatives considered

- **Teach the dashboard the run-view rules.** Rejected: it would be a fifth copy of the progress, phase-state, and spend
  rules, free to drift from the other four.
- **Attach the view to each event.** Rejected: `runview` imports `orchestrate`, so `orchestrate` cannot name a view
  without a cycle. An `any` field would hide the contract, and moving the types into `orchestrate` would reverse the
  run-view package choice.
- **Load the view in a wrapping `Observer` in `cli`.** Rejected: it would read files on the runner's goroutine and slow
  the run with display work.
- **Send a richer plan (tokens, roles, lanes) in events.** Rejected: it would keep a second builder of the same view,
  kept in step by hand.

## Implementation notes

- `EventState` is a trigger, not a payload. The dashboard coalesces triggers so at most one load is in flight and one is
  queued; a failed load keeps the previous frame and logs one activity line.
- The runner keeps a `phaseNames` map for Herdr progress events. The old lane-level plan refreshes are gone, so phase
  names update when the run loop reloads the design.
- `taskClock` is the only per-task live state left in the dashboard. Finished task time and spend come from the view;
  the current task uses its open `InFlight` window and the turn clock.
- Dashboard tests feed view fixtures, including the shared `internal/runview/testdata` parallel-group project. The
  agreement test loads it through `runview.Load`, so the dashboard is checked against the same code as `status --json`.
- Progress can lag an approval by one save. A task stays open until the save carrying its checkpoint is loaded.

## Follow-ups

- Run a small parallel change with `--ui dashboard` beside `good-vibes status --json` and the Herdr panel, and confirm
  done counts, phase markers, and run spend match after each save.
- Consider throttling or batching `EventState` loads if a long run's save rate makes the dashboard read disk too often.
