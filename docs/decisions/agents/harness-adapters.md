---
id: adr-harness-adapters
title: Harness adapters for batch runs
type: decision
summary: Extend `harness.Request` instead of adding a second interface.
area: agents
closed: "2026-10-28"
---

# Harness adapters for batch runs

## Context

Milestone 3 shipped one adapter for one harness. It starts an interactive Claude Code session and hands the terminal to
the user. That is the whole default flow, but it is not enough for an orchestrated run, where the binary starts several
agents per task and must know when each one finishes. The plan names OpenCode, Antigravity, and a generic command
template for v1, and the orchestrator cannot be built against a registry with one entry.

`internal/harness` cannot express a batch run. `Request` has no model, no session handle, and no permission level, so an
adapter cannot resume a session or keep a reviewer read-only. `Result` carries no session id, so even a resumed
conversation is lost between calls. The registry knows only `claude`, and there is no way to configure a command
template or map abstract model tiers to real models.

## Goals and non-goals

Provide harness adapters supporting model, session, and permission parameters for batch execution. Non-goals: replacing
interactive terminal sessions.

## Decision

Extend `harness.Request` instead of adding a second interface. A request gains a mode (interactive or batch), an
optional model, an optional session id to resume, and a permission level. A result gains the session id the harness
reported, so the caller can resume it.

Add adapters for OpenCode, Antigravity, and a generic command template. The registry takes per-harness options from
config: a tier-to-model map and, for the generic adapter, an argv template. `implement` keeps its current interactive
behavior; `--mode` arrives with the orchestrator.
