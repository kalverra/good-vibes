---
slug: review-cadence
status: implementing
created: "2026-11-03"
---

# Phase-level review cadence and vertical task scoping

## Context

In run `20261103-020738-tui-hybrid-views`, 19 reviewer turns ran across 4 phases, taking 22.2 minutes and 12.2M
cache-read tokens. 18 of those 19 turns were rubber-stamp approvals with zero findings. Only one review turn caught
blockers, and it reviewed a complete feature slice rather than a micro-task.

Reviewing after every micro-task creates severe waste:

1. **High overhead for zero signal.** Reviewing 7-line documentation edits, pure test additions, or trivial wiring
   changes costs 30 to 60 seconds and hundreds of thousands of cached tokens per turn, even though mechanical
   verification already passed.
2. **Horizontal tasks fight how coding models work.** When designs split work into separate tasks for data structures,
   helpers, wiring, unit tests, and docs, the worker often implements the whole phase on the first task anyway (as
   happened in Phase 1, 3, and 4). Later tasks then do almost nothing while still paying for worker turns, verify runs,
   and reviewer turns.
3. **Redundant full-suite test runs.** Workers run `go test -count=1 ./...` multiple times per turn, bypassing the Go
   build cache and adding minutes of dead time, even though the binary runs full verification after every turn.
4. **Overwritten verification logs.** The binary logs verification to `verify-r<round>.log`, overwriting earlier task
   verification results within the same round.

This change builds on `implement-profiles`, which removes built-in modes. Run behavior comes from plain `[implement]`
settings with defaults, and a profile can only change those values.

## Goals and non-goals

**Goals:**

- Add a review cadence setting. With `phase`, the default, verify runs after every task and reviewers run once per phase
  against the full phase diff. With `task`, reviewers run after every task, as today.
- Skip reviewer turns when verify passed and the reviewed diff touches only tests or docs, whatever the cadence.
- Lower the default round limit from 3 to 2.
- Tell workers not to run full test suites with `-count=1` while iterating.
- Name verification logs by phase, task, and round so history is preserved.
- Update the design skill to favor 1–3 vertical tasks per phase (code and tests together) and drop placeholder
  `Docs: none` tasks.

**Non-goals:**

- Removing verify between tasks; every task still runs the verify commands.
- Removing per-task review. People who want it set the cadence to `task`, in plain config or a profile.
- Tying cadence or round limits to a profile name. Both are plain settings with defaults.
- Changing reviewer verdict schemas or consensus rules.

## Decision

Make review cadence a plain setting that defaults to phase. Each task still commits a checkpoint and runs verify, but
reviewers run once at the end of the phase over the cumulative phase diff. This puts review attention on integrated
behavior, where blockers actually appear, and cuts reviewer turns by up to 75%. A blocker sends the phase back to the
worker for a fix turn, and the phase review runs again.

The loop keeps one shape. The cadence only decides which checkpoint the review step compares against: the last task or
the start of the phase. The trivial-diff skip is a rule of the review step itself, so it applies to both cadences. The
default round limit drops to 2, since fixes that do not converge in two rounds benefit more from human direction than
continued spinning. A profile may set cadence and round limit like any other run setting.

Add prompt and workflow rules alongside the loop change. Tell the worker to run only package-level tests without
`-count=1` while developing, name verification logs with phase and task, and guide the design skill to produce vertical
tasks that include their own tests rather than fragmented horizontal layers.
