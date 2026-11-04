---
slug: change-review-cadence
status: designed
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T22:02:08Z"
depends_on:
    - lane-ownership
    - tui-run-view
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

Cadence is also all-or-nothing today. It is one run-wide value, so a person who wants one risky phase reviewed early
must review every phase early, or none.

## Goals and non-goals

**Goals:**

- Add a cadence that reviews only once, after the last phase, against the whole change. Make it the default.
- Keep verify after every worker turn, so each task and phase still has to build and pass its checks.
- Keep the existing `phase` and `task` cadences for people who want earlier review.
- Let each phase have its own cadence, so one risky phase can get early review while the rest wait for the final review.
- Make sure every run with review on reviews at least once. A run must not finish without any review just because the
  final gate has no reviewers configured.
- Make the start screen, `--print`, `status`, `watch`, and the Herdr panel show when each phase will be reviewed, so
  nobody expects a phase review that will not happen.

**Non-goals:**

- Removing phase or task review. They stay as settings, profile values, and per-phase choices.
- Changing the final gate's verify, fix loop, budgets, or resume behavior.
- Changing reviewer verdicts, consensus rules, or the tests-and-docs review skip for phase and task cadences.
- Choosing a phase's cadence from its effort. The `effort-ratings` change does that on top of this one.
- Changing single interactive sessions.

## Decision

Add a third value to `review_cadence`, `change`, and make it the default. With `change`, each task runs the worker and
verify, then is approved and checkpointed with no reviewer turn. Each phase writes its handoff without a phase review.
After the last phase, the final gate reviews the whole change, the same way it does today. A blocker there goes to the
final worker, verify runs again, and reviewers check the new whole-change diff. Phase nits do not exist under this
cadence, so handoffs carry no reviewer notes. Final review nits go to the run's open nits as they do now.

Cadence becomes a per-phase value. The run setting or profile gives the default, and the phase roster can override it
for any phase. A phase set to `phase` or `task` is reviewed on that schedule and then again inside the whole-change
review. The final review always runs when any phase uses `change`. When the final gate has no reviewers of its own, it
uses the run's reviewers. `--no-reviewers` still turns all review off for one run, and `--print` says so.

The roster shows each phase's review timing next to its agents:

- **Start screen.** Each phase row shows its cadence. A `change` phase shows its worker and reads `reviewed at end`
  instead of a reviewer list. A `phase` or `task` phase shows its reviewers as today. One key cycles the selected
  phase's cadence. `A` copies a phase's worker, cadence, and reviewers to every phase. The `Final gate` row is always
  shown when any phase uses `change`, because that row now holds the reviewers who will judge the work. If its reviewers
  came from the run's reviewers, the row says so.
- **`--print` and `status`.** Each phase line names its cadence. The final gate line names its reviewers and where they
  came from.
- **Watch and the Herdr panel.** A phase under `change` cadence shows no review pill. It shows a muted `review at end`
  marker instead, so an approved phase is not mistaken for a reviewed one. The final gate gets its own row in the phase
  stream, with its review pill and verdict link. Folded summary rows count only reviews that ran.
- **Resume.** The saved roster keeps each phase's cadence. A resume uses it even if config changed, like the agents.
- **Parallel groups.** Lanes under `change` cadence skip lane review. Landing and the combined verify run as today. The
  final review covers every lane's work.

This beats the alternatives. Keeping `phase` as the default and asking people to turn on the final gate leaves the
common case paying for both passes. Dropping phase review entirely removes a useful option for risky phases, where
catching a problem early saves rework. A run-wide cadence would force that choice on every phase at once. A per-phase
cadence fits the roster, which already sets each phase's agents. It keeps one loop, where the setting only decides when
reviewers run.

The cost is later feedback. A blocker found in the final review can mean rework across several phases, and a
whole-change diff is harder to review than one phase. Per-phase cadence is the escape hatch for a phase where that risk
is too high.
