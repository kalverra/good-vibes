---
id: adr-herdr-runner
title: Run agents in Herdr panes
type: decision
summary: Add a Herdr runner alongside the headless one.
area: herdr
closed: "2026-10-29"
---

# Run agents in Herdr panes

## Context

An orchestrated run drives harnesses as child processes. Their output streams into one terminal, and a permission prompt
has two bad outcomes: the process waits invisibly, or the turn fails and the whole run stops. A person who wants to
watch the work or answer a question has to read raw logs and hope the process is still alive.

Herdr already hosts interactive agents, shows whether each one is working, idle, or blocked, and lets a person step into
the pane. Good-vibes already reports run progress there, but the run still spawns headless processes.

There is no way to watch a worker or reviewer actually do the work, and no way to answer a permission or question prompt
without abandoning the run. A blocked agent looks like a stalled run.

## Goals and non-goals

Run worker and reviewer turns in visible Herdr panes for observation and intervention. Non-goals: building a built-in
terminal multiplexer.

## Decision

Add a Herdr runner alongside the headless one. When selected, the worker and each reviewer run as interactive agents in
their own Herdr panes, in the run worktree. The binary keeps the same loop, file-based verdicts, and handoffs, but sends
each turn to a pane instead of a child process.

When an agent blocks, the run stops and points at the pane. A person answers the prompt, then resumes the run; the turn
is not sent twice. Verdicts, checkpoints, and commits stay file-based, so the existing flow is unchanged.

Headless stays the default. The Herdr runner is opt-in and requires running inside Herdr.
