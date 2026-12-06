---
id: adr-converge-review-loop
title: Review where the risk is, and make each final round build on the last
type: decision
summary: Suggest each phase's review cadence from its ratings and the phase count, and make every final-gate round build on the one before it instead of starting over.
area: review
touched:
    - .agents/skills/gv-design
    - GLOSSARY.md
    - internal/cli
    - internal/config
    - internal/feed
    - internal/harness
    - internal/herdr
    - internal/herdr/mod
    - internal/orchestrate
    - internal/orchestrate/prompts
    - internal/runner
    - internal/runview
    - internal/templates/files/skills/design
    - internal/tui
related:
    - agent-access
    - commands
    - config
    - configuration
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
closed: "2026-12-06"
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

## Overview

Review now follows the risk, and later final rounds build on the round before instead of restarting. The start plan
suggests a cadence for each phase and a final worker from the ratings; the docs pass runs on its own agent; run-constant
review text lives in the harness's cached prefix; and the gate reviews the fix, not the whole change, after round 1.

```mermaid
flowchart LR
  subgraph Before
    B1[ratings] -->|pick pair only| B2[every phase: change cadence]
    B2 --> B3[final round: whole diff, every round]
    B3 --> B4[reviewer and docs pass share one agent]
    B4 -->|agent stop and restart| B5[new conversation, slim prompt]
    B3 -->|any finding blocks| B3
  end

  subgraph After
    A1[change and phase ratings + phase count] --> A2[suggested cadence per phase, with reason]
    A2 --> A3[phase or task review where risk is high]
    A3 --> A4[final round 1: whole diff, high effort]
    A5[docs pass: own agent] -.-> A4
    A6[system text and effort in the cached prefix] -.-> A4
    A4 --> A7[later rounds: prior findings + fix diff, resumed agent]
    A7 -->|late non-blocking finding| A8[follow-up in the close-out]
    A7 -->|Correctness or Docs finding| A7
    A7 -->|budget spent| A9[accept findings, or stop]
  end
```

## Consequences

- **Easier:** high-risk phases get their own review before the final gate, so the gate meets a smaller diff and fewer
  rounds.
- **Easier:** the reviewer and docs pass keep separate agents, and stable review text sits in the prompt cache, so later
  rounds resume instead of paying to rebuild context.
- **Easier:** a late naming or design finding no longer forces another round; it lands in the close-out with the rest of
  the follow-ups.
- **Easier:** a spent review budget has one visible remedy, `--accept-findings`, in the stop reason, the CLI, and the
  Herdr panel.
- **Easier:** a planner sees the suggested review plan while rating phases, and a person sees the suggestion and its
  reason on the start screen before accepting it.
- **Harder:** the run wall now holds a second final agent, and layouts sized for two final panes may crowd.
- **Harder:** final agents are long-lived, so a changed system text or effort level silently restarts one and loses the
  cache. Keeping those fields run-constant is now a design constraint, not a detail.
- **Harder:** the cadence suggestion changes the default review behavior of projects that relied on `change`, and a
  suggestion that moves every phase off `change` can leave the final gate with no reviewers.
- **Harder:** deferral trusts the bracketed category, so a correctness bug labeled Design can wait for the close-out.
- **Revisit:** the final round number is `FinalReviews` in prompts and file names but `GateState.Round` in the loop, and
  the two diverge on resume.
- **Revisit:** follow-ups dedupe by exact text and category, so a reviewer that rephrases a deferred finding adds a
  second entry.
- **Revisit:** a spent-budget stop embeds the full finding text, which can make the one-line stop reason multi-line.

## Alternatives considered

- **A fixed cadence default, or one derived from the change's max risk.** Rejected: it is all-or-nothing and fits
  neither a one-phase docs edit nor a four-phase concurrency change, and leaving it off by default is what let
  `hold-blocked-turns` build unreviewed.
- **Capping final rounds.** Rejected: the late rounds in `hold-blocked-turns` found real correctness bugs, so a cap
  alone would ship them.
- **Fixing caching only.** Rejected: it makes each round cheaper but does not reduce the number of rounds.
- **A stable first user message instead of system text.** Rejected: Claude Code places its cache breakpoint at the end
  of the user message, so a stable first message never hits across conversations.
- **One shared session for the docs pass and the reviewer.** Rejected: the two write different verdict contracts, and
  sharing one agent is what stopped the reviewer conversation on every switch.
- **Asking an LLM to choose the cadence.** Rejected: a small deterministic table covers the rule and stays inspectable
  in config.
- **A hidden checkpoint ref for the last reviewed tree.** Rejected in favor of the `write-tree` id, which uses the same
  snapshot path and feeds `DiffSince` directly.

## Implementation notes

- `SuggestCadence` takes `[]change.Phase`, not the `[]implement.PhaseBrief` the design named; the type never existed.
- Effort, `blocking_after`, and `late_blocking` are saved in `RunSettings`, not only read from config, so a resume keeps
  the rules the run started with. `blocking_after` is a pointer so an explicit zero survives.
- The final-worker suggestion needed fields the design did not name: `FinalLineup` gained `WorkerSource` and
  `WorkerReason`.
- `roleAdapter.Resumes` adopts a saved token when this process has no token but a live agent holds one, matching `keep`.
  A different live token or a missing agent still reports no resume.
- A custom `implement.prompts.final_reviewer` is now turn text only; the review standards always come from the embedded
  system template, so the override can no longer drop them.
- `defer_limit = 0` means no cap. Unrated phases stay at `change`, so a project with no phase ratings is not pushed into
  phase reviews.
- The late-round test counts the visible review round as `GateState.Round + 1`, because `Round` counts fix rounds and
  resets on resume.
- A run-wide reviewer edit moves the suggested final worker with the first phase reviewer; a phase edit does not cancel
  it. A person who edits the final worker back to the suggested role keeps the `suggested` source.
- Limits a maintainer will hit: `status` and the feed show the saved cadence source and never recompute it after a
  config change; `--accept-findings` is a resume choice and is ignored on a new run; `--effort` only reaches Claude;
  OpenCode and Antigravity read the system text in the first prompt, so their first turn is larger; and the
  `resolveFinalLineup` fallback applies the final-worker suggestion only when the run saved a pair rating.

## Follow-ups

- **Pick one final round number.** Use `FinalReviews` or the loop round consistently in prompts, verdict file names, and
  the blocking rule, so a resumed run and its late-blocking threshold cannot disagree.
- **Dedupe follow-ups by location.** Match deferred findings by file and category, or fuzzy text, so a rephrased finding
  does not appear twice in the close-out.
- **Shorten the spent-budget stop reason.** Use the first finding line plus its path, or a count and a pointer to the
  verdict file, so status and the feed keep a one-line reason.
- **Make the final-worker rule one path.** Apply risk `final.worker` overlays on the plain orchestrated lineup path and
  cover the `resolveFinalLineup` suggestion fallback, so the documented precedence holds everywhere.
- **Warn when the suggestion turns the gate off.** On the start screen and in `--print`, flag a cadence plan with no
  `change` phase and no explicit final reviewers or verify turns, since that combination produces no final gate.
- **Extend deep round-1 effort beyond Claude.** Pass a reasoning level to OpenCode and Antigravity where their harness
  exposes one, so the first, deepest review is not Claude-only.

## Docs checked

- docs/concepts/configuration.md — still true: it describes the layer order, env naming, and profile overlay, none of
  which the diff changes. The new keys (`implement.suggest.*`, `final.blocking_after`, `final.late_blocking`,
  `final.effort`) are listed in the config reference, which the doc links to and which the change regenerated. Profiles
  still overlay `implement.*` by key, so the new final keys follow the same rule. (docs:claude@claude-opus-5-5)
- docs/concepts/implement-sessions.md — updated
- docs/guides/agent-access.md — still true: it covers how `guide` and the skill stubs deliver embedded skills, not what
  each skill says. The design skill only gains a sentence about reading the suggested cadence that `good-vibes design`
  prints, and the guide's account of `guide design`, the `Next:` hint, and stubs still holds.
  (docs:claude@claude-opus-5-5)
