---
id: adr-default-implement
title: Default implement and the Claude Code adapter
type: decision
summary: Add `good-vibes implement <slug>` with a harness adapter seam that starts an interactive session.
area: orchestration
closed: "2026-10-28"
---

# Default implement and the Claude Code adapter

## Context

The flow stops before the work starts. An agent can write a proposal and a design, and `check` can validate both, but a
person still has to copy the design, the handoff, and the next phase into a harness by hand. That copy step is where a
session starts from the wrong phase or misses the last handoff, and it makes the design's task list decorative: nothing
reads it to decide what comes next.

There is no `good-vibes implement <slug>`. The README promises it and `default_harness` is a config key with nothing
behind it. Nothing chooses the next phase, nothing gathers the context a session needs, and nothing knows how to start a
harness.

## Goals and non-goals

Implement `good-vibes implement <slug>` with Claude Code as the default harness. Non-goals: multi-agent orchestration or
automated reviews.

## Decision

Add `good-vibes implement <slug>`. It reads the change, picks the first phase with an unfinished task, builds a prompt
from the design, the latest handoff, and that phase, and starts the configured harness interactively. `--print` prints
the prompt instead, so a person can read or paste it without launching anything. A run marks the change `implementing`.

Add `internal/harness` with a small adapter seam and one adapter for Claude Code. The adapter starts a session in the
project directory and hands it the prompt. Other harnesses wait for the next milestone. This default behavior is
provisional; the seam exists so orchestrated runs can reuse it.
