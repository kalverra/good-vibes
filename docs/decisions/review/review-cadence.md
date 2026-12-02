---
id: adr-review-cadence
title: Phase-level review cadence and vertical task scoping
type: decision
summary: Make review cadence a plain setting that defaults to phase.
area: review
closed: "2026-11-03"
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

## Consequences

Orchestrated runs now review once per phase by default. Every task still runs verify and writes a checkpoint, but
reviewers see the integrated phase diff instead of a stack of micro-task diffs. A phase blocker starts a fix round
against the same diff base and is reviewed again. `implement.review_cadence = "task"` restores per-task review for
people who want it.

Reviewer work drops sharply without losing verify coverage. The default `max_rounds` also drops from 3 to 2, so a fix
that will not converge stops sooner and asks for a person. A diff that touches only tests, docs, or the change folder
skips review entirely, and the dashboard still shows the skip.

Designs now describe 1–3 vertical tasks per phase. Each task ships behavior with its tests, so later tasks rarely find
the work already done. A `Docs:` task is optional: docs go in the task that changes behavior, or in one phase-ending
Docs task when they span the phase. The worker prompt asks for targeted package tests instead of full-suite runs with
`-count=1`, and every verify writes its own log, so no step overwrites another's output.

Harder: phase cadence finds a flawed early task only after the whole phase, so a bad foundation costs more rework than
per-task review would. Later tasks build on it before anyone looks. Skipped reviews rely on verify and on the next phase
review, so a weak test-only diff can pass unseen. Treating the change folder as docs means a phase that edits only
proposal, design, or handoffs is never reviewed. A phase review uses one reviewer conversation per phase, whatever
`reviewer_session` says, so per-task reviewer memory is not available under the default cadence.

Revisit first: the skip rule's breadth. An edit to any file under `changes/<slug>/` counts as docs because task approval
ticks `design.md` in every phase diff. That makes the skip work, but it also means change notes alone never reach a
reviewer.

## Alternatives considered

- **Keep per-task review as the default.** Rejected: the run that motivated this change spent 18 of 19 reviewer turns
  approving with zero findings, mostly on small docs and test edits. Phase review puts attention where blockers appear.
- **Tie cadence to a mode or profile name.** Rejected: `implement-profiles` removed names that change the loop. Cadence
  is a plain setting with a default, and any profile may set it.
- **Run the phase code review as part of the handoff review.** Rejected: the handoff review checks the written handoff,
  not the code, and it is optional. Mixing them would report a code blocker as a handoff problem.
- **Keep the round limit at 3.** Rejected: a fix that has not converged in two rounds needs human direction more than
  another automatic attempt.
- **Keep horizontal tasks and a mandatory `Docs:` task.** Rejected: it creates do-nothing tasks, forces separate test
  and docs turns, and the worker often implements the whole phase on the first task anyway.
- **Keep workers running the full suite while iterating.** Rejected: the binary runs full verify after every turn, and
  `-count=1` bypasses the build cache, so the extra runs only add dead time.

## Implementation notes

- The skip rule had to treat the change folder as docs. Task approval ticks `design.md`, so every phase diff carries a
  change-folder path; without the exception, phase review could never skip.
- Phase fix turns use a dedicated `renderPhaseFix` prompt, not `renderWorker`. The task prompt implies one task is in
  progress, which is wrong for a phase-wide fix.
- `endPhase` re-reads `design.md` after the phase review so a fix turn's edits are visible. The phase title is used as
  written, because this repo's phase headings already include the `Phase N:` prefix.
- A phase fix writes a checkpoint named `phase-<n>-review-<round>`. It shows up in commit grouping as an extra task-like
  line.
- Verify logs use the global task number, not the task's position in the phase. This matches `worker-p<t>` and
  `review-p<t>` log names.
- Cadence is saved in `Run.Settings`. A run started before this change has no saved value and resumes with the current
  config default, `phase`.
- Existing loop tests set `review_cadence = "task"` in their shared fixture to keep their original intent. New tests set
  `phase` explicitly.
- The E2E `broken` fixture can no longer prove refusal with a missing Docs task. It now uses a phase with no tasks.
- Config validation moved its per-profile checks into `validateProfiles` to keep `Validate` under the lint complexity
  limit.

## Follow-ups

- Save verify output in run state, or re-run verify on resume, so a phase review resumed after a non-blocker stop does
  not run with an empty verify result.
- Replace the `Docs: none` placeholder tasks in loop fixtures with real tasks, updating the expected global task numbers
  and verify-log names at the same time.
- Fix the `.agents/skills/implement/SKILL.md` copy that says `--mode` while its template says `--style orchestrated`.
- Decide whether a change-folder-only diff should skip review, or whether change notes deserve a reviewer turn.
- Give handoff verification its own log scope if it ever runs, extending `verifyLogName`.
