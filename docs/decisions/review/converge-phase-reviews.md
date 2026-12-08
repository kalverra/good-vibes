---
id: adr-converge-phase-reviews
title: Converge task and phase reviews across rounds and resumes
type: decision
summary: Bring the final gate's follow-up review model and late-round narrowing to task and phase reviews, and anchor both to saved per-scope review history so continuity survives a resume.
area: review
touched:
    - GLOSSARY.md
    - internal/config
    - internal/orchestrate
    - internal/orchestrate/prompts
related:
    - config
    - configuration
    - glossary
    - orchestrated-runs
    - run-state
closed: "2026-12-08"
---

# Converge task and phase reviews across rounds and resumes

## Context

`converge-review-loop` turned on suggested `phase` review cadence for medium- and high-risk phases and made the final
gate converge by narrowing later rounds to follow-up checks and late-blocking categories. Task and phase reviews did not
get those convergence rules.

The `default-review-standards` run (2026-12-06 to 2026-12-07) hit the resulting wall on both Phase 1 (4 review attempts,
1 resume) and Phase 2 (6 review attempts, 2 resumes, still stopped). Every cycle looked the same:

- **Round 1** ran a fresh reviewer over the entire phase diff and raised 4 to 5 findings.
- **Round 2** confirmed the worker fixed every finding, then raised 1 or 2 small follow-up issues (a missing test for a
  new branch, a minor duplication) and hit the 2-round budget.
- **Resume** reset the round counter to 1 and, under Herdr, cleared the saved reviewer session because Herdr session
  tokens live in the previous process. The next review started a brand-new conversation with zero memory of earlier
  rounds and re-audited the entire phase diff from scratch, finding a fresh batch of 4 architecture and test issues that
  the earlier reviewer had not flagged.

```mermaid
flowchart LR
  R1["Round 1: fresh reviewer<br/>whole phase diff"] -->|4-5 findings| W1[worker fixes]
  W1 --> R2["Round 2: same session<br/>1-2 follow-up findings"]
  R2 -->|max rounds reached| STOP[run stops]
  STOP -->|resume: reset round to 1,<br/>drop Herdr session| R1
```

Three gaps combine to create this loop:

1. **Later task and phase rounds re-audit the whole diff.** Unlike the final gate, task and phase reviews have no
   follow-up mode that carries prior findings and focuses on the fix diff.
2. **Resume erases review continuity.** Dropping a Herdr session on resume is unavoidable when the old process is gone,
   but the run already has the last verdict and last-reviewed commit on disk. Not passing them into the new session
   turns every resume into a cold audit.
3. **Every finding category blocks forever on task and phase reviews, and the round count resets on resume.** A single
   non-correctness finding after a fix stops the run, and resetting the round counter on resume hides how many rounds
   the phase has already spent.

## Goals and non-goals

Solve this now because suggested `phase` cadence is now the default for medium- and high-risk work, so the exact
non-convergence loop that `converge-review-loop` fixed in the final gate now blocks phases before a change even reaches
the final gate.

Goals:

- After the first review of a task or phase, later review rounds—including the first round after a resume—focus on
  confirming prior findings and reviewing the fix diff, raising issues in untouched code only for correctness bugs.
- Resuming a stopped task or phase review under Herdr continues the review from saved findings and the last-reviewed
  point instead of starting a cold full-diff audit.
- Task and phase reviews narrow to blocking categories (such as correctness and docs) after a cumulative round
  threshold, recording remaining non-blocking findings as follow-ups rather than stalling the phase.
- A person can see those follow-ups in the run summary and close-out alongside final-gate follow-ups.

Non-goals:

- Keeping Herdr agent processes alive across a stopped run or changing how Herdr owns session tokens.
- Raising the default `max_rounds` budget globally as a workaround for non-converging reviews.
- Changing how `converge-review-loop` selects review cadence, pairs, or final-gate behavior.
- Adding a `--accept-findings` override for mid-run phases; late-round narrowing handles non-blocking findings
  automatically while keeping correctness bugs blocking.

## Decision

Bring the final gate's follow-up review model and late-round narrowing to task and phase reviews, and anchor both to
saved per-scope review history so continuity survives a resume.

```mermaid
flowchart LR
  subgraph Before
    B1[review round 1: whole diff] --> B2[later round: whole diff,<br/>any category blocks]
    B2 -->|max rounds| B3[stop and resume:<br/>round resets, session dropped]
    B3 --> B1
  end
  subgraph After
    A1[review round 1: whole diff,<br/>save findings and reviewed ref]:::new --> A2["later round (or post-resume):<br/>prior findings + fix diff only"]:::new
    A2 -->|correctness only in untouched code| A3{cumulative round past<br/>blocking threshold?}:::new
    A3 -->|no: all findings block| A2
    A3 -->|yes: non-blocking -> follow-ups| A4[approve phase or task<br/>and carry follow-ups to close-out]:::new
    A3 -->|yes: correctness finding| A2
  end
  classDef new stroke-width:3px
```

**Follow-up review turns for tasks and phases.** Round 1 reviews the full task or phase diff at full depth and records
the reviewed commit alongside the verdict. Every subsequent round for that same task or phase—whether in the same
session or in a fresh session after a resume—receives the previous round's findings and the diff since the last review.
It verifies each fix, reviews the fix diff, and only raises a new finding in untouched code when it is a correctness
bug.

**Continuity across resume.** The run tracks cumulative review rounds and the last-reviewed point per active task or
phase scope independently of the per-run retry budget. When a person resumes after hitting `max_rounds`, the run grants
a fresh retry window without resetting cumulative review history, so a fresh Herdr reviewer still runs in follow-up mode
and respects the late-round narrowing threshold.

**Late-round narrowing and follow-ups.** After the configured blocking threshold (defaulting to the same late-blocking
categories the final gate uses), non-blocking findings no longer hold the task or phase open. The review approves and
records those findings as follow-ups that flow into the run summary and close-out, while correctness bugs continue to
block until fixed.

**Why this way.**

- Simply raising `max_rounds` burns more tokens without fixing the cold-audit loop whenever a run does stop and resume,
  and still lets style or test nits block a phase indefinitely.
- Trying to persist Herdr conversations across process restarts couples review convergence to one runner; carrying
  structured review state in the run record works identically for Herdr and headless runs.
- Reusing the final gate's follow-up prompt shape, late-blocking rules, and follow-up record keeps one mental model
  across task, phase, and final reviews instead of inventing a second mechanism.

**Complexity and risk ratings.** `complexity` is `medium` because the change coordinates saved run state, review prompt
selection, round budgeting, and follow-up aggregation across task, phase, and resume seams while preserving existing
final-gate invariants. `risk` is `medium` because a mistake in follow-up diff slicing or cumulative round tracking could
either drop a real bug or stall a resumed run, though the orchestrator has strong unit and whole-run test coverage with
real git fixtures.

**High-level doc amendment.** This change amends `glossary` to widen the definition of `Follow-up` from final-gate
findings alone to late-round non-blocking findings from task, phase, and final reviews.

## Overview

Task and phase reviews now follow the same review shape the final gate already used: a saved per-scope history,
follow-up rounds built from the last judged tree, and late-round narrowing. The change that shipped:

```mermaid
flowchart LR
  subgraph Before
    B1["Round 1: fresh reviewer<br/>over the whole diff"] --> B2["Later round: whole diff again,<br/>every category blocks"]
    B2 -->|max rounds| B3["Stop and resume: round resets,<br/>reviewer session dropped, findings lost"]
    B3 --> B1
  end
  subgraph After
    A1["Round 1: whole diff,<br/>save reviewed tree + findings"] --> A2["Later round or post-resume:<br/>prior findings + fix-only diff"]
    A2 --> A3{"Cumulative rounds<br/>past blocking_after?"}
    A3 -->|no| A2
    A3 -->|"yes: non-blocking finding"| A4["Approve; finding becomes a follow-up<br/>in summary and close-out"]
    A3 -->|"yes: correctness or uncategorized"| A2
    A5["Integration review:<br/>always fresh, keeps no history"]
  end
```

## Consequences

- Easier: a resumed task or phase review continues from saved findings and a fix-only diff instead of cold-auditing the
  whole diff, so resume no longer resets convergence.
- Easier: a late style or test nit no longer holds a task or phase open forever. Past `blocking_after`, only correctness
  and docs block, and the rest land in the close-out and summary.
- Easier: one `splitFindings` rule and one `reviewFollowUp` type serve task, phase, and final reviews, so there is one
  mental model to change.
- Harder: `Cursor.Review` is lifecycle state that every approval and phase boundary must clear. A missed seam is not
  cosmetic; it makes the next scope silently run in follow-up mode, which is exactly what happened to integration
  reviews before the round-2 fix.
- Harder: two more git processes per review read the judged tree, so the git budget moved from 66 to 70.
- Harder: a project that overrides `implement.prompts.reviewer` keeps late-round narrowing but loses the follow-up block
  until its template renders `.FollowUp`.
- Revisit: `AllFollowUps` ignores unlanded group lanes, so a run that stops before landing keeps those findings only in
  lane state.
- Revisit: the summary still heads its follow-up list under `## Final gate`, even when the gate never ran.
- Revisit: a review round that produces no verdicts still approves, so a no-diff or all-reviewers-blocked round skips
  narrowing rather than staying open.

## Alternatives considered

- **Raise `max_rounds` globally.** Rejected. It burns more tokens without fixing the cold-audit loop on a resume, and
  still lets style or test nits block a phase indefinitely.
- **Keep Herdr conversations alive across a stopped run.** Rejected. Herdr tokens live in the old process, so this would
  couple review convergence to one runner. Saved review state in `state.json` works the same for Herdr and headless
  runs.
- **Reuse `implement.final.blocking_after` and `implement.final.late_blocking`.** Rejected. Shared keys would tie the
  task/phase budget to the final gate's, so a project could not tighten one without the other. Parallel `implement.*`
  keys keep the same defaults without surprising existing final-gate configs.
- **Build a phase-only follow-up path.** Rejected in favor of reusing the final gate's follow-up struct, verdict parser,
  and splitting rule, which avoids the two implementations drifting.
- **Require a commit for the reviewed point.** Rejected. Task reviews run before approval commits the checkpoint;
  `worktree.Tree()` already powers the final gate and works on an uncommitted tree.
- **Bring integration reviews fully into the follow-up lifecycle** (clear the saved review and apply the split).
  Rejected in round 2 as the larger change. Keeping integration outside the mechanism, via an explicit `reviewHistory`
  value, is smaller and leaves its approve callback unchanged.

## Implementation notes

- Review state is recorded on the cursor, but the round loop does the save. Saving inside the recorder emitted an extra
  `state` event and broke the round-trace goldens; the existing save after a rejection or approval persists the same
  state.
- The verdict split lives in one policy pass rather than filtering verdicts afterward. That keeps saved findings, the
  approval decision, and `feedback.md` from ever disagreeing about a category.
- The saved `late_blocking` list omits no field, unlike the design's tag, so an empty saved list survives a save instead
  of falling back to config on resume.
- The new config checks moved into an existing review validation function because inline checks pushed `Config.Validate`
  over the cyclomatic-complexity limit.
- Integration reviews were the seam the plan missed: `lane.review` is shared by task, phase, and integration reviews, so
  the first cut saved integration history on the run cursor, and later integration rounds followed up their own
  findings. The fix makes the history an explicit argument at each call site; integration still shares one verdict path
  across rounds, a pre-existing quirk that the follow-up decision does not depend on.
- A documented invariant now carries weight: every approval clears the saved review. Saves at phase boundaries rely on
  the existing step save rather than an extra one, so a future change that removes that save would also drop review
  state.

## Follow-ups

- Split the run summary's follow-up list into its own section, so a run with no final gate does not head the list under
  `## Final gate`.
- Make `AllFollowUps` read unlanded group lanes, or state why a stopped-before-landing run drops those findings from the
  summary and close-out.
- Decide whether a review round with no verdicts should stay open, instead of approving the way an empty verdict list
  always has.
- Give integration reviews their own verdict path per group attempt instead of the run cursor's attempt, so separate
  rounds do not overwrite each other's files.
- Consider profile mirroring for `implement.blocking_after` and `implement.late_blocking` if per-profile narrowing is
  wanted; they are top-level settings today.

## Docs checked

- docs/concepts/configuration.md — still true: it covers the config layers, their order, env naming, and profile
  overlay. The diff adds two plain `implement.*` keys (`blocking_after`, `late_blocking`) with defaults and validation;
  they use the same merge path, so no layer or override rule changed. The key list and defaults live in
  `docs/reference/config.md`, which the diff already updated. (docs:claude@claude-sonnet-5-5)
