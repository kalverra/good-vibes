---
slug: herdr-app
status: implementing
created: "2026-11-02"
---

# Integrate with the Herdr desktop app

## Context

Good-vibes talks to Herdr today, but to the older `herdr` terminal multiplexer. The new Herdr desktop app runs its
terminals and agents on a different program, herdr-core (`hc`), and it does not set the markers our integration looks
for. Inside the app, a run's sidebar status, its stop toast, and the Herdr runner all go quiet: the display is inert and
the runner refuses to start. This session runs inside the app and shows exactly that.

The app is also a better fit for our loop than the multiplexer was. It already tracks agents as `working`, `blocked`,
`idle`, or `done`, rolls the most urgent status up to the tab and space, and raises its own toast and sound when an
agent needs a person. Its core starts, prompts, waits on, and reads agents, which is the work our runner does through
the multiplexer today. And it can hold a run's helpers as sub-agents of the run, instead of splitting the screen into
one small pane per role.

A person who works in the Herdr desktop app gets none of good-vibes' Herdr support. They cannot see a run's state in the
app, are not told when a run stops, and cannot watch or step into the worker and reviewers.

## Goals and non-goals

Make good-vibes report status and run worker/reviewers natively in the Herdr desktop app. Non-goals: rebuilding
`good-vibes watch` as an app panel, shipping layouts/themes, or running agents on remote Herdr machines.

## Decision

Make good-vibes work natively in the Herdr desktop app, in two parts that match today's two parts:

1. **Status.** A run reports itself to the app as an agent. It shows as working while it runs, blocked when it stops for
   a person, and done when it finishes. The app's own agent list, tab and space badges, toast, and sound then do the
   rest; we stop raising our own toast there.
2. **Runner.** The Herdr runner starts the worker and reviewers through herdr-core, as children of the run in the same
   tab. They show in the app's agents list, a person can peek at or pin any of them, and a blocked agent blocks the run
   the same way it does today. Pane names, resume, and the "answer it, then resume" flow keep working.

The older multiplexer keeps working while it exists. Good-vibes picks the right target from the environment it runs in,
so no new setting is needed to use the app.

**Worth doing later, as its own proposal:** a small Herdr panel that lists active changes and their phase, with buttons
that run good-vibes commands. It is the only part that needs code in the app's mod language. Wait until the two parts
above are in use and the panel still feels missing.

**Not worth doing:**

- Rebuilding `good-vibes watch` as an app panel. The terminal dashboard already works in any pane, including one in the
  app. A second copy in another language doubles the upkeep.
- Shipping layouts, keys, or themes. Those belong to the person, and the app replaces its own on every start.
- Running agents on remote Herdr machines. The core supports it, but runs need a local worktree today. Revisit when
  someone asks.
- Opening each run's worktree as its own Herdr space. The app's worktree spaces are useful, but a run already lives in
  its own worktree, and an extra space per run adds clutter to the sidebar without adding control.

The app is young (version 0.1.x, with releases every few days). We depend only on its documented command line, not on
its files or internals, so its changes reach us through one narrow seam.
