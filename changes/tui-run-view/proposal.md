---
slug: tui-run-view
status: designed
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T15:01:24Z"
depends_on:
    - usage-rollup
    - run-view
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
