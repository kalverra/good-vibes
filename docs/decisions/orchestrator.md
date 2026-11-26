---
id: adr-orchestrator
title: Orchestrated implementation runs
type: decision
summary: Add `good-vibes implement <slug> --mode <name>` with the presets `simple`, `balanced`, `intense`, and `extreme`, model tiers mapped per harness, and custom modes that extend a preset.
area: orchestration
closed: "2026-10-28"
---

# Orchestrated implementation runs

## Context

The default implement flow hands one phase to one interactive session and trusts it to do everything right: implement,
test, tick boxes, and write the handoff. A person has to watch, and the design's rules are advice, not enforcement. The
plan calls for modes where several agents work and review a change while the binary holds the invariants, so a run can
go for an hour and be trusted or resumed.

`implement` has no mode, no worktree, no verify loop, and no reviewers. Nothing re-reads the design between tasks,
nothing stops an agent from ticking its own boxes or committing, and a stopped session leaves no record to resume.
Milestones 1–3 built the pieces this loop needs — TODO parsing, handoffs, harness adapters, run state, worktrees,
checkpoints — but nothing drives them.

## Goals and non-goals

Implement automated worker-verify-reviewer execution loops in isolated worktrees. Non-goals: replacing single-session
interactive implement.

## Decision

Add `good-vibes implement <slug> --mode <name>` with the presets `simple`, `balanced`, `intense`, and `extreme`, model
tiers mapped per harness, and custom modes that extend a preset. A run creates or reuses a worktree on `gv/<slug>`, then
works task by task: a worker turn, the project's verify commands, N reviewers in parallel, feedback on blockers, and a
hidden checkpoint on approval. The binary alone ticks boxes, writes checkpoints and commits, and manages the worktree;
it resets an agent that does any of those.

A run stops on `max_rounds`, a harness error, a timeout, or `max_run_duration`, and `--resume` continues from the saved
state. Phase ends ask the worker for the handoff and reviewers check it. `status` reads the run worktree while a run is
unfinished, and the main tree refuses design edits until it closes.
