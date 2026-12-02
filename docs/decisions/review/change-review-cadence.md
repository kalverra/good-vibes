---
id: adr-change-review-cadence
title: Review once per change by default
type: decision
summary: Add a third value to `review_cadence`, `change`, and make it the default.
area: review
closed: "2026-11-04"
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

## Consequences

The default run now keeps the fast loop: worker, verify, approve, handoff, and one final review of the whole change. A
run no longer pays for a phase reviewer pass that mostly repeats the final one. A phase that needs early feedback can
still opt into `phase` or `task` cadence in the roster, and only that phase pays for the extra reviews.

The cost is later feedback. A blocker in the final review can mean rework across several phases, and the reviewer reads
a whole-change diff instead of one phase. Large changes above the inline limit fall back to the diff stat and file, so
the review can be shallower. The final gate's own fix budget is the stop point when that rework runs long.

The final review is now the safe default. When any phase uses change cadence, the gate runs even with no
`implement.final.reviewers`, using the reviewers of the last `change` phase and saying so in the start screen,
`--print`, and `status`. `--no-reviewers` remains the single switch that turns every reviewer off.

## Alternatives considered

**Keep `phase` as the default and make the final gate optional.** Rejected because the common case still pays for two
passes, and a warning on an unattended run is easy to miss. The fallback reviewers make the safe outcome automatic.

**Drop phase and task review entirely.** Rejected because early review is useful for a risky phase. Catching a design
problem before later phases build on it saves more than the review costs.

**Make `change` a run-wide setting only.** Rejected because it forces one choice on every phase. The roster already sets
each phase's agents, so cadence follows the same per-phase path. A phase set to `phase` or `task` is reviewed on that
schedule and again in the final review.

**Review handoffs under change cadence.** Rejected because no reviewer saw the phase. The handoff check would become a
cold read of every phase's diff, which is the final review's job.

## Implementation notes

- `Roles.Equal` still compares only agents and rounds, as designed. A cadence-only roster change therefore goes through
  one `adoptLineup` helper, used by `applyRoles` and `useLastGroupLineup`, so an unchanged lineup keeps its reviewer
  conversations and the same save path handles every cadence update. Resume handling does the same through
  `applyRunRoles`.
- `FinalRoles` needed `ReviewersFrom` in addition to `FinalLineup`, so the existing conversion between them keeps the
  source marker. The start screen needed a per-style `FinalPlan`, because a gate that is off by config must still appear
  when a phase moves to change cadence, and its reviewers must follow the roster.
- A run saved before per-phase cadence has no lineup cadence. It resumes with its saved `RunSettings.ReviewCadence`; a
  run from before that setting existed resumes under the new `change` default. That is visible in the resume preview.
- The Herdr panel is JavaScript and has no test harness in this repository. Its changes were checked with
  `node --check`; the Go feed tests cover the fields it reads.

## Follow-ups

- Add a JavaScript test harness for the Herdr panel so the change-cadence chip, the dropped telemetry pill, and the
  Final gate card have direct coverage.
- Decide whether a whole-change diff above the inline limit should split the final review by phase or by file group when
  final verdicts come back shallow.
