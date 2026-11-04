---
slug: change-review-cadence
status: proposed
created: 2026-11-04
---

# Review once per change by default

## Context

An orchestrated run reviews once per phase by default (`review_cadence = "phase"`). Verify runs after every worker turn,
and reviewers check each phase's diff before its handoff. The optional final gate can then review the whole change a
second time.

Phase review still costs a lot for what it finds. The `review-cadence` change cut per-task review because most reviewer
turns approved with no findings, and the one review that caught blockers was looking at a complete feature slice. A
phase is still a slice of the change, not the whole change. Phase reviewers cannot see a seam added in one phase and
bypassed in the next, a helper duplicated across phases, or docs that disagree with each other. The final gate already
looks for those cross-phase problems. A run that turns on both pays for one reviewer pass per phase plus a final pass.
The last pass is the only one that sees the change as the proposal describes it.

Phase review also slows down unattended runs. Each phase waits for its reviewers before the next phase can start, and a
blocker found mid-run stops progress on later phases even when the fix is small.

## Goals and non-goals

**Goals:**

- Add a cadence that reviews only once, after the last phase, against the whole change. Make it the default.
- Keep verify after every worker turn, so each task and phase still has to build and pass its checks.
- Keep the existing `phase` and `task` cadences for people who want earlier review.
- Make sure the new default always reviews. A run with this cadence must not finish with no review at all because the
  final gate has no reviewers configured.

**Non-goals:**

- Removing phase or task review. They stay as settings and profile values.
- Changing the final gate's verify, fix loop, budgets, or resume behavior.
- Changing reviewer verdicts, consensus rules, or the tests-and-docs review skip for phase and task cadences.
- Changing single interactive sessions.

## Decision

Add a third value to `review_cadence`, `change`, and make it the default. With `change`, each task runs the worker and
verify, then is approved and checkpointed with no reviewer turn. Each phase writes its handoff without a phase review.
After the last phase, the final gate reviews the whole change, the same way it does today. A blocker there goes to the
final worker, verify runs again, and reviewers check the new whole-change diff.

Under `change` cadence, the final review is the only review, so it must run. When the final gate has no reviewers of its
own, it uses the run's reviewers instead. `--no-reviewers` still turns review off for one run. The design decides how
the phase roster shows this, since per-phase reviewers no longer run under this cadence.

This beats the alternatives. Keeping `phase` as the default and asking people to turn on the final gate leaves the
common case paying for both passes. Dropping phase review entirely removes a useful option for risky changes and long
runs where catching a problem early saves rework. A new cadence value fits the existing model: one loop, a setting that
picks when reviewers run, and profiles that can choose a different value.
