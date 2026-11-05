---
slug: effort-ratings
status: implementing
created: "2026-11-04"
accepted_by:
    - Adam
accepted_at: "2026-11-04T22:02:08Z"
depends_on:
    - change-review-cadence
---

# Rate changes and phases by effort

## Context

Before an orchestrated run, a person picks a profile and edits the phase roster: a worker, reviewers, and (after
`change-review-cadence`) a review cadence for each phase. Nothing in the change folder helps with that choice. A phase
that renames a flag and a phase that rewrites the run loop look the same on the start screen. The person has to open the
design, read each phase, and judge how hard it is. Usually they skip that step and run every phase with one lineup. Easy
phases then pay for a strong model and reviews they do not need, and hard phases get a weak model and no early review.

The author already knows a lot about effort while writing the proposal and design: which phases are mechanical and which
change core behavior. That judgment is never written down, so it is lost before the run starts. A person scanning
`status`, the TUI, or the Herdr panel also cannot see which changes and phases are risky.

## Goals and non-goals

**Goals:**

- Let a proposal, a design, and each design phase carry an effort rating from a small fixed scale: `easy`, `medium`, or
  `hard`.
- Have the propose and design skills ask the author to rate the change and each phase, with a short reason.
- Let a person set, for each rating, the default run settings: worker, reviewers, review cadence, round limit, and final
  gate. For example: `easy` uses a `mid` worker and `change` cadence; `hard` uses a `top` worker, two reviewers, and
  `phase` cadence.
- Use the design's rating to pick the run's defaults and each phase's rating to prefill that phase's roster row. Flags
  and edits on the start screen still win.
- Show ratings everywhere a change or phase appears: `status`, `--print`, the start screen and its roster, the `watch`
  dashboard, and the Herdr panel's change switcher, change card, and phase stream.
- `check` reports a rating that is not on the scale.

**Non-goals:**

- Measuring effort automatically from diffs, past runs, token use, or model output.
- Ratings changing the loop's steps. A rating only picks settings the person wrote down.
- Built-in settings for any rating. good-vibes ships the scale, not anyone's taste in models.
- Requiring ratings. An unrated change or phase uses the current defaults.
- Ratings on single tasks. A phase is the smallest unit the roster understands.
- Per-phase round limits or final gate settings. Those stay run-wide and come from the design's rating.

## Decision

Add an optional effort rating to the proposal and design front matter and to each phase in the design's TODO. The
proposal rating is the author's first guess at the whole change. The design rating replaces it once the work is planned,
and each phase may carry its own. A phase with no rating inherits the design's rating. The scale is fixed at three
levels so ratings stay comparable across changes and authors.

A rating picks settings through a profile. Config maps each rating to a profile the person wrote, so a rating's defaults
are a normal, reusable set of run settings. When a run starts, the design's rating picks the run's profile: its agents,
cadence, round limit, and final gate. Each phase's rating then prefills that phase's roster row with the worker,
reviewers, and cadence from its own profile. The roster is where per-phase settings already live, so a `hard` phase in
an `easy` change gets stronger agents and early review without changing the rest of the run. The order of precedence is
flags first, then start screen edits, then the explicit `--profile` or `implement.profile`, then the rating's profile,
then plain defaults. The loop runs the same for every rating. This matches the `implement-profiles` decision: settings
are plain values, and names never change the steps.

Ratings are shown as one short badge, such as `easy`, `med`, or `hard`, in every place a change or phase is listed. The
binary puts ratings in the same status data that `status`, `watch`, and the Herdr panel already read, so every view
shows the same rating without parsing the design itself. In the Herdr panel, the change switcher and card header show
the design's rating. Phase cards and expanded phase rows show each phase's rating. A folded summary row shows a rating
only when every phase it covers shares it. On the start screen, each roster row shows its phase's rating and which
profile prefilled it.

This beats the alternatives. Free-form labels or numeric scores invite drift: one author's "hard" is another's "7". A
fixed three-level scale is coarse, but it is enough to pick settings. Mapping ratings to profiles reuses the one way
good-vibes already names a set of run settings, rather than adding a second settings block per rating. Inferring effort
from the design text or past runs would be guesswork, and it would hide the reason for a choice. The author already
knows why a phase is hard and can say so in one line.
