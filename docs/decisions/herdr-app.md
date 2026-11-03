---
id: adr-herdr-app
title: Integrate with the Herdr desktop app
type: decision
summary: 'Make good-vibes work natively in the Herdr desktop app, in two parts that match today''s two parts: 1.'
last_verified: "2026-11-02"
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

## Consequences

Good-vibes now works in both Herdr products. Inside the desktop app a run reports itself as an agent, so the app's own
agent list, tab and space badges, toast, and sound do the work. The worker and reviewers run as sub-agents of the run's
terminal instead of one small pane per role. The older multiplexer keeps its behavior, and one environment check picks
the target, so `runner = "herdr"` still means "the Herdr this run sits in" and no project has to configure anything.

Easier: a person in the app can see, peek at, pin, and answer any role, and a blocked turn still stops the run. The app,
not good-vibes, raises the stop note.

Harder: every Herdr call now splits along two products. The desktop app also owns more of the experience than the
multiplexer did, so its protocol quirks become ours. A status badge lives only as long as the good-vibes process. After
`blocked` or `done` the badge clears on exit and only the app's transition note remains; a lasting badge would need a
kept terminal or an app panel. Core agents also die with the run's terminal, so a resume starts fresh agents, the same
as answering a missing pane today.

Revisit the two-host split if the multiplexer ever goes away: `legacyHost`, `herdr_split`, parent panes, and the split
direction all exist only for it.

## Alternatives considered

- **A config key that picks desktop app or multiplexer.** Rejected: detection from the environment needs no setup and
  keeps the display and the runner from disagreeing.
- **Rebuild `good-vibes watch` as an app panel.** Rejected: the terminal dashboard already works in an app pane, and a
  second copy in the app's mod language doubles the upkeep.
- **Ship layouts, keys, or themes.** Rejected: those belong to the person, and the app replaces its own on every start.
- **Run agents on remote Herdr machines.** Deferred: runs need a local worktree today.
- **Open each run's worktree as its own Herdr space.** Rejected: a run already has a worktree, and a space per run adds
  sidebar clutter without adding control.

## Implementation notes

- `herdr.Detect` is the single seam. `HC_TERMINAL_ID` wins, then `HERDR_ENV` with a pane id, then none. The display and
  the runner both call it.
- The OSC 7501 payload is not documented in the app's files. Phase 1 confirmed it against a live `hc` 0.1.17: `state` is
  required, `msg` and `title` are base64, and a bad record is dropped whole. Every record repeats `app` and `title`
  because a later record replaces the earlier one.
- A blocked `hc send` refusal returns an error, not a blocked turn. The prompt never reached the agent, so setting
  `Pending` would claim a turn that never ran. The error names the agent, and the resume sends the prompt again.
- `start` reads the terminal with `hc get` after `hc run` because the `run` reply carries no status; that is how a
  startup dialog shows as blocked before the first prompt.
- Setup errors name the CLI actually probed: `herdr-core CLI (hc)` or `herdr CLI`. The seam for a changed `hc` JSON is
  `internal/runner/core.go`, and decode errors name the failing command.
- The design named `internal/orchestrate/run_test.go` for the `newDisplay` test. That package is `orchestrate_test` and
  cannot call the unexported function, so the test lives in `internal/orchestrate/display_test.go`.
- There is no automated live-`hc` test. The checked-in tests use a fake `hc`; the live exercise was manual because it
  needs a running app and a real terminal.
- `herdr_split` applies only to the multiplexer. Core agents are sub-agents of the run's terminal.

## Follow-ups

- Propose the Herdr panel that lists active changes and their phase, with buttons that run good-vibes commands. Wait
  until the status and runner parts have been used and the panel still feels missing.
- Add an automated live-`hc` test if the app gains a headless or scriptable mode, so the fake-`hc` tests stop being the
  only automated coverage.
- Revisit remote Herdr machines when a run can use a worktree that is not local.
- Remove the legacy-only `Options.ParentPane`, `Options.Split`, and `agentInfo.Pane` if the multiplexer is retired.
