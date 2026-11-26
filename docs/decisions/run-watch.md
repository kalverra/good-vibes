---
id: adr-run-watch
title: Watch a run in the terminal
type: decision
summary: 'Add `good-vibes watch [slug]`: a read-only terminal dashboard for one run.'
area: tui
closed: "2026-10-29"
---

# Watch a run in the terminal

## Context

A run's state is spread across `.good-vibes/runs/<id>/`: `state.json` holds the position, the newest `.log` holds the
worker's output, and the review files hold verdicts. `good-vibes status` prints one snapshot, and the terminal output
scrolls away. A person supervising a long run, especially from another terminal, has to tail logs and open files to know
what is happening.

Inside Herdr the sidebar shows the position, but the details live in panes and logs. Headless runs have no sidebar at
all.

There is no single, live, low-noise view of what a run is doing: its phase, task, round, last verify, latest review, and
the tail of its output. Watching means juggling a scrollback and several files.

## Goals and non-goals

Provide a live terminal dashboard showing current run progress and role turns. Non-goals: creating a browser-based web
dashboard.

## Decision

Add `good-vibes watch [slug]`: a read-only terminal dashboard for one run. It refreshes from the run's state and files,
shows the phase, task, round, verify result, checkpoints, latest review, nits, stop reason, and the tail of the newest
transcript, and exits when the run is done or the person presses Ctrl-C.

It works with or without Herdr, takes no dependency on a TUI library, and never changes a run. `--once` prints a single
frame for scripts or a quick look. Watching with no slug follows the only unfinished run and asks for a slug when
several are active.
