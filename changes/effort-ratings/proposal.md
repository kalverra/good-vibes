---
slug: effort-ratings
status: proposed
created: 2026-11-04
---

# Rate changes and phases by effort

## Context

Before an orchestrated run, a person picks a profile and edits the phase roster: a worker and reviewers for each phase.
Nothing in the change folder helps with that choice. A phase that renames a flag and a phase that rewrites the run loop
look the same on the start screen. The person has to open the design, read each phase, and judge how hard it is. Usually
they skip that step and run every phase with one lineup. Easy phases then pay for a strong model, or hard phases get a
weak one.

The author already knows a lot about effort while writing the proposal and design: which phases are mechanical and which
change core behavior. That judgment is never written down, so it is lost before the run starts.

## Goals and non-goals

**Goals:**

- Let a proposal, a design, and each design phase carry an effort rating from a small fixed scale: `easy`, `medium`, or
  `hard`.
- Have the propose and design skills ask the author to rate the change and each phase, with a short reason.
- Show the ratings where people choose run settings: the start screen, the phase roster, and `status`.
- Let config map a rating to a profile, so the start screen prefills each phase's lineup from its rating. A person can
  still edit any phase before confirming.
- `check` reports a rating that is not on the scale.

**Non-goals:**

- Measuring effort automatically from diffs, past runs, token use, or model output.
- Ratings changing loop behavior directly. A rating only picks settings through a profile the person wrote.
- Built-in mappings or profiles. good-vibes ships the scale, not anyone's taste in models.
- Requiring ratings. An unrated change or phase uses the current defaults.
- Ratings on single tasks. A phase is the smallest unit the roster understands.

## Decision

Add an optional effort rating to the proposal and design front matter and to each phase in the design's TODO. The
proposal rating is the author's first guess at the whole change. The design rating replaces it once the work is planned,
and each phase may carry its own. A phase with no rating inherits the design's rating. The scale is fixed at three
levels so ratings stay comparable across changes and authors.

Ratings guide settings through profiles, not new rules in the loop. Config may name a profile for each rating. When a
run starts, the change's rating picks the default profile, and each phase's rating prefills that phase's roster lineup
from its mapped profile. Flags and the person's edits on the start screen still win. This keeps the loop the same for
every rating, which matches the `implement-profiles` decision: settings are plain values, and names never change the
steps.

This beats the alternatives. Free-form labels or numeric scores invite drift: one author's "hard" is another's "7". A
fixed three-level scale is coarse, but it is enough to pick a lineup. Inferring effort from the design text or past runs
would be guesswork, and it would hide the reason for a choice. The author already knows why a phase is hard and can say
so in one line.
