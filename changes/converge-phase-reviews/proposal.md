---
slug: converge-phase-reviews
status: implementing
created: "2026-12-07"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-07T17:58:44Z"
area: review
amends:
    - glossary
complexity: medium
risk: medium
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
