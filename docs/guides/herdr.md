---
id: herdr
title: Run inside Herdr
type: guide
summary: See an orchestrated run's phase, task, and stop reason in the Herdr sidebar and toast.
tags: [herdr, orchestrated-runs, display, notifications]
related: [orchestrated-runs, commands]
sources: ["internal/herdr/*.go", "internal/orchestrate/run.go"]
last_verified: 2026-10-28
---
# Run inside Herdr

Herdr shows what the agents in its panes are doing. An orchestrated run is not one agent, so good-vibes reports
its own progress to the pane it runs in. Nothing changes outside Herdr.

## What you see

- The pane title becomes `gv <slug>` while the run is active.
- The sidebar state label shows `working=p<phase> t<task> r<round>`, or `working=starting` before the first
  task.
- The pane metadata carries `change`, `run`, `mode`, `phase`, `task`, and `round` tokens. Agent sidebars can
  use them as `$change`, `$run`, and so on.
- A stop clears the working label, marks the pane `blocked=<reason>`, and raises a toast titled
  `good-vibes: <slug> stopped` with the reason and the needs-attention sound.
- A finished run marks the pane `done=complete`. Completion does not raise a toast.

The terminal output is unchanged. The sidebar is a second view of the same run.

## Requirements

- Run inside a Herdr pane, so `HERDR_ENV=1` and `HERDR_PANE_ID` are set. Good-vibes ignores the display when
  either is missing.
- Keep `herdr` on `PATH`. If a report fails, the run prints one warning and continues. A display failure never
  stops a run or changes its status.

Nothing needs to be enabled in config. The display is tied to Herdr's environment, not to a project setting.

## What is not here yet

The Herdr *runner*, where the worker and reviewers run in their own panes so you can watch or step in, is a
later milestone. This is display only: the run still spawns headless harness processes.

See [orchestrated runs](../concepts/orchestrated-runs.md) for the loop and its limits.
