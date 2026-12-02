---
id: adr-herdr-display
title: Herdr progress and notifications
type: decision
summary: 'When `HERDR_ENV=1`, report run progress to the current pane through `herdr pane report-metadata`: change, run, phase, task, and state.'
area: herdr
closed: "2026-10-29"
---

# Herdr progress and notifications

## Context

An orchestrated run is meant to go unattended. Today its progress exists only in the terminal that started it. If that
terminal is hidden, or the person switched to another tab, they cannot tell which change is running, which phase and
task it reached, or why it stopped. Inside Herdr the sidebar already shows that state for agents, but good-vibes reports
nothing.

A run inside Herdr looks like an idle terminal. The only way to see progress is to keep its pane visible, and a stopped
run waits silently for someone to notice.

## Goals and non-goals

Send run progress and blocked notifications to Herdr pane status and toasts. Non-goals: creating custom GUI notification
daemons.

## Decision

When `HERDR_ENV=1`, report run progress to the current pane through `herdr pane report-metadata`: change, run, phase,
task, and state. When a run stops, also send a `herdr notification show` toast with the reason. The reports are
best-effort: a missing or failing `herdr` command never changes a run's result. Nothing changes outside Herdr, and the
full herdr runner stays in a later milestone.
