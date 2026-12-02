---
id: adr-effort-ratings
title: Rate changes and phases by effort
type: decision
summary: Add an optional effort rating to the proposal, the design, and each phase in the design's TODO.
area: review
closed: "2026-11-05"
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

Add an optional effort rating to the proposal front matter, an `Effort:` line in the design, and a line in each phase of
the design's TODO. The proposal rating is the author's first guess at the whole change. The design rating replaces it
once the work is planned, and each phase may carry its own. A phase with no rating inherits the design's rating. The
scale is fixed at three levels so ratings stay comparable across changes and authors.

A rating picks settings through a profile. Config maps each rating to a profile the person wrote, so a rating's defaults
are a normal, reusable set of run settings. When a run starts, the design's rating picks the run's profile: its agents,
cadence, round limit, and final gate. Each phase's rating then prefills that phase's roster row with the worker,
reviewers, and cadence from its own profile. The roster is where per-phase settings already live, so a `hard` phase in
an `easy` change gets stronger agents and early review without changing the rest of the run. Flags and start screen
edits still win, and the run profile otherwise comes from `--profile`, then the change's rating mapped through
`implement.effort`, then `implement.profile`, then plain settings. The loop runs the same for every rating. This matches
the `implement-profiles` decision: settings are plain values, and names never change the steps.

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

## Consequences

The author's judgment about difficulty now survives the proposal. A rating is one line, and it picks run settings the
person already wrote as a profile. A hard phase gets a stronger worker, more reviewers, and early review without
changing the rest of the run. An easy phase stops paying for reviews and a top model it does not need. The rating and
its reason also reach every view through the status data, so nobody reads the design again to find the risky phase.

Easier: one scale and one mapping. `implement.effort` points a level at a profile, so ratings reuse the existing
settings mechanism instead of adding a second block. Unrated changes behave as before, and the start screen shows the
prefilled roster before anything runs. The binary computes the effective rating once, in `runview`, and `status`,
`watch`, the dashboard, and the panel all agree.

Harder: there is another config layer to get wrong. A key that is not a level and a value that names no profile both
fail to load, and an unset mapping silently falls back to plain settings. Profile choice now has four steps, and a
change rating can outrank `implement.profile`. The start screen has two pieces of state to keep in step, the prefilled
roster and the profile label, and only the first clears on an edit. The three-level scale also lives in the change
package, config validation, and the panel's JavaScript.

Revisit: whether a rating should reach settings beyond the worker, reviewers, and cadence, and whether `by effort`
should remain a separate style rather than the default behavior of every orchestrated style.

## Alternatives considered

**Free-form labels or numeric scores.** Rejected because ratings must be comparable across changes and authors. "Hard"
means different things to different people, and a 1-to-7 score invites drift. Three levels are coarse, but enough to
pick settings.

**Inferring effort from diffs, past runs, token use, or model output.** Rejected because it is guesswork and hides the
reason for a choice. The author already knows why a phase is hard and can say it in one sentence.

**A second settings block per rating.** Rejected because profiles already name a set of run settings. A parallel block
would duplicate every key and every validation rule.

**Design front matter for the design's rating.** Rejected because `design.md` has no front matter. Adding one for a
single key is a second format to parse. The `Effort:` line follows the `Parallel:` grammar the TODO parser already
knows.

**Per-phase mapping for every setting.** Rejected because round limits and final gate settings are run-wide. A phase
rating only reaches the roster fields: worker, reviewers, and cadence.

**Ranking `implement.profile` above the change rating.** The proposal ordered it that way; the design reversed it.
Rejected because any default profile would silently switch ratings off, and the change rating is the more specific
signal.

**Requiring ratings.** Rejected because an unrated change or phase should keep today's defaults.

## Implementation notes

- The fallback helper shipped as `change.EffectiveEffort`, not `ChangeEffort`. The design's approach uses the new name;
  the phase 1 task text still says the old one.
- Line tracking was not in the design. `Todo.EffortLine`, `Phase.EffortLine`, and a rescan of the proposal front matter
  exist so `check` can name the file and line, as the verification section required.
- The run profile's precedence changed from the proposal. `--profile`, the change rating, `implement.profile`, then
  plain settings is the shipped order; the rating beats the default profile.
- `Brief.PhaseEffort` and `Brief.DesignEffort` repeat the phase-else-design fallback that `Todo` already implements.
  Both paths agree today, but the rule has two homes.
- The start screen's `Profile: <name> (from <source>)` label is captured once from the initial choice. Switching to a
  named profile or the single-session style leaves the old label in place, even though the submitted run uses the new
  selection.
- Switching to `by effort` after startup on a single-phase design drops the prefilled roster. `changeStyle` gates
  planning on `canPlan()`, which needs more than one phase, and that clears the roster.
- A phase that only a lane names takes the change rating and the design's reason. Editing the design mid-run changes the
  label for a phase that is already running.
- A segment shows a rating only when every phase in it shares one. Mixed segments show nothing, and a segment is
  inherited only when every phase inherited.
- The panel's chip is `flex-none`, so narrow cards truncate the title before they drop the chip. `hard` uses `ansi3`
  because the Herdr theme has no warning token.
- The panel is JavaScript with no test harness. The feed tests and the golden file cover the data behind the chips; the
  drawing itself is unchecked.
- The feed fields are additive, so `feed.Version` stays at 3.
- The `internal/runview/testdata/project/.good-vibes/` fixture and its `.gitignore` exception came along from phase 1.
  They are unrelated to ratings but were needed for runview tests in a fresh worktree.

## Follow-ups

- Refresh the start screen header when the selected style or profile changes, so the profile label cannot go stale.
- Keep the prefilled roster when switching to `by effort` on a single-phase design, or explain why the style is not
  offered there.
- Share one phase-else-design fallback between `Brief` and `Todo`, so the rule has a single implementation.
- Give the effort scale one home instead of copies in `internal/change`, `internal/config`, and `internal/herdr/mod`.
- Add a JavaScript test harness for the Herdr panel, starting with the effort chips on the switcher, card header, phase
  cards, expanded rows, and folded segments.
- Decide whether a phase rating should ever set run-wide values, such as the round limit, or stay limited to the roster.
- Check whether other testdata under a `.good-vibes/` path needs its own `.gitignore` exception, since the current rule
  unignores one fixture directory.
