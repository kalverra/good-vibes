---
slug: converge-review-loop
status: implementing
created: "2026-12-05"
summary: Suggest each phase's review cadence from its ratings and the phase count, and make every final-gate round build on the one before it instead of starting over.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-05T18:36:33Z"
area: review
complexity: high
risk: medium
---

# Review where the risk is, and make each final round build on the last

## Context

The `hold-blocked-turns` run (2026-12-05) shows the problem. The change was rated `high` complexity and `high` risk,
with four phases: two `high`/`high` and two `medium`/`medium`. It ran 9 final-gate rounds, and the user had to resume
twice. Opus review cost about $13.40, while the run summary reported $3.49 (a separate change fixes that count).

Three things drove it.

**Nothing was reviewed until the end.** `review_cadence` defaults to `change`, and `implement.risk` sets no cadence by
default, so the ratings changed nothing. A fast worker built 7 tasks and 66 files with no review, and the roster's
reviewer never ran. Most final findings belonged to one phase: the retry transcript match, a dead read-model field,
stale guide lines, duplicated config reads. A phase review would have caught them for a fraction of the cost.

**Each final round started over.** Round 1 took 23 minutes and found 4 issues. Rounds 2 to 9 took 1 to 2 minutes each
and found 1 to 3 new issues each. Some had been in the code since round 1, and others came from the last fix ("the final
fix made this common"). Every round re-read the whole diff, and any finding blocked, so the gate kept finding something
new.

**The reviewer conversation never survived.** The docs pass and reviewer 1 share one hosted agent. Moving from one
session to the other stops the agent, so each of the 18 review turns started a new conversation. The run still thought
the reviewer's session was live, so 6 rounds got the slim resume prompt with no review standards and no proposal. Cache
writes were 68% of the Opus spend: each new conversation rewrote 45k to 100k tokens at the 1-hour write price. A real
resume would have read them back for about 1/40 of that.

```mermaid
flowchart LR
  T[7 tasks, no review] --> FG[final gate: whole diff]
  FG --> R[reviewer 1 agent]
  R -->|stops agent| D[docs pass, same agent]
  D -->|stops agent| R2[next round: new conversation, slim prompt]
  R2 -->|any finding blocks| FG
```

## Goals and non-goals

Solve it now because high-risk changes are where people want orchestrated runs most, and that is where review spend
grows without bound.

Goals:

- A run suggests a review cadence for each phase from that phase's complexity and risk, the change's ratings, and the
  number of phases, with a one-line reason the person can accept or change.
- A change like `hold-blocked-turns` finishes the final gate in 3 rounds or fewer.
- A final round after the first checks the last round's findings and the fix, instead of reviewing the whole change
  again.
- A reviewer that the run expects to resume really resumes, and a fresh agent always gets the full prompt.
- A resumed review round reads most of its context from the prompt cache instead of writing it again.

Non-goals:

- Counting the final gate's spend correctly across restarts. `count-final-gate-spend` fixes that.
- Cutting repeated verify runs, such as the race check rerunning after a docs-only fix.
- Asking an LLM to choose the cadence. The rule is a small, deterministic table that config can override.
- Changing the pair rules or which models a rating picks.

## Decision

Suggest the cadence the way pairs are suggested today, and turn the final gate's later rounds into narrower follow-up
reviews.

```mermaid
flowchart LR
  subgraph Before
    B1[ratings] -->|pick pair only| B2[every phase: change cadence]
    B2 --> B3[final gate: whole diff every round]
    B3 -->|any finding| B3
  end
  subgraph After
    A1[change and phase ratings + phase count]:::new --> A2[suggested cadence per phase, with reason]:::new
    A2 -->|person accepts or edits| A3[phase or task review where risk is high]
    A3 --> A4[final round 1: whole diff, full depth]
    A4 --> A5[later rounds: last findings + fix diff, resumed session]:::new
    A5 -->|correctness only in untouched code| A5
    A5 -->|budget spent| A6[approve with follow-ups or stop]:::new
  end
  classDef new stroke-width:3px
```

**Suggested cadence.** The binary maps each phase's ratings to a cadence: `high` risk gets `task` or `phase` review,
`medium` risk or `high` complexity gets `phase`, and `low`/`low` stays `change`. The phase count adjusts it: when many
phases would defer to the final gate, the riskiest move to `phase` so the final review never meets a large unreviewed
diff. The start screen, `--print`, and `status` show the suggestion and its reason beside each phase, as `suggested`
pairs are shown today. An explicit `review_cadence`, an `implement.risk` override, or a person's edit still wins. The
planner sees the same suggestion when it rates phases, so it can split a phase that would cost too much to review.

**Final rounds that converge.**

- Round 1 reviews the whole change at full depth.
- Each later round gets its previous findings and the diff since it last reviewed. It confirms each fix and reviews the
  fix. It raises a new issue in code the fix did not touch only when the issue is a correctness bug.
- After round 2, non-correctness findings become follow-ups in the close-out instead of another round.
- When the budget runs out, a person can approve with the open findings as follow-ups, or stop.
- The final fix worker is suggested from the change's ratings too, because a weak fixer on a high-risk change caused
  several later rounds.

**Sessions that survive.**

- The docs pass gets its own agent, so the reviewer's conversation lasts across rounds and reads its context from the
  cache.
- When the runner had to start a fresh agent, the run sends the full prompt, never the slim one.
- Review text that is the same every round (the role, rules, and standards) goes where the harness caches it across
  conversations, ahead of anything that changes per round.

**Why this way.**

- A fixed cadence default can't fit both a one-phase docs edit and a four-phase concurrency change. Mapping cadence from
  max risk is all-or-nothing and is off by default. A suggestion per phase puts review where the risk is and keeps the
  person in charge.
- Capping final rounds alone would ship the late correctness bugs this run found.
- Fixing caching alone would make each round cheaper but would not reduce the number of rounds.

**Why `high` complexity.** Session ownership in the hosted runner is subtle: this run's bug came from two sessions
sharing one agent. The round rules must keep exactly one verdict per round across resume.

**Why `medium` risk.** A mistake wastes money or skips a review a person can see on the start screen, but it does not
touch the code or git state a run produces, and fake harnesses cover the round loop and session reuse.
