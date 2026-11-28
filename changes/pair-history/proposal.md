---
slug: pair-history
status: implementing
created: "2026-11-27"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-11-28T01:48:01Z"
area: runs
amends:
    - glossary
complexity: medium
risk: low
---

# Offer the lineups a person actually uses

## Context

The start screen is meant to open on the worker and reviewer lineup a person uses all the time. It often opens on one
they have never used. A person who runs DeepSeek with a Sonnet or Opus reviewer on every change sees an untried model
such as Terra instead.

The cause is how the screen builds its list. History is one slot, and it is mostly empty:

- History reads only the saved pair record. Pair records began on Nov 25. In this repo, 2 of 83 run folders have one.
  Runs started from a plain orchestrated choice, a profile, or a per-phase edit never write one, even though their
  worker and reviewers are saved in the run.
- History returns only the newest run that matches the change's rating. A one-off run replaces the lineup used twenty
  times. A high-rated change with no past high run gets nothing.
- When history is empty, ranked suggestions fill the screen. They pick the cheapest or strongest installed model with a
  price and a score, so a new model wins by being new. The first suggestion becomes the one the screen opens on.

The data to do better is already on disk. In this repo, DeepSeek V4.1 Flash with Sonnet 5.5 ran 23 times, more than any
other lineup, and the screen could not offer it.

```mermaid
flowchart LR
  RUNS[83 past runs] -->|2 have a pair record| HIS[history: one slot,<br/>newest run, same rating]
  HIS -->|usually empty| SCR[start screen]
  PRICE[price and IQ ranking] -->|fills the gap| SCR
  SCR -->|opens on| TOP[first suggestion:<br/>often an untried model]
```

## Goals and non-goals

**Why now:** `run-pairs` made the lineup the one choice a person makes at every start. A wrong default there costs a
whole run's budget, and the person pays the correction on every start.

**Success looks like:**

- The screen offers the lineups a person has run, most used first, and opens on one of them.
- Every past run counts, whatever choice started it. A run from before pair records counts too.
- One unusual run does not push out a lineup that was used many times.
- A lineup whose model or harness is gone is not offered as used history.
- Ranked suggestions stay, as a short tail labeled `suggested`. A person with no history still gets a start.
- Config, profile, and `--pair` keep their place ahead of history.

**Non-goals:**

- Changing how suggestions rank models, or the warnings on a pair.
- A new store or file for history. Run state already holds what is needed.
- Learning from outcomes, such as which pairs passed review. This counts use, not quality.
- Sharing history across projects or machines.
- A way to pin or clear a lineup. That is a follow-up.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[run state] -->|pair record only| B2[newest, same rating]
    B2 --> B3[one history pair]
    B4[price and IQ ranking] --> B5[up to three suggestions]
    B3 --> B6[screen: config, history, suggestions]
    B5 --> B6
    B6 -->|opens on| B7[first suggestion when history is empty]
  end
  subgraph After
    A1[run state] -->|every run's lineup| A2[count by lineup]:::new
    A2 --> A3[several used lineups, most used first]:::new
    A4[price and IQ ranking] --> A5[short suggested tail]
    A3 --> A6[screen: config, used lineups, suggestions]
    A5 --> A6
    A6 -->|opens on| A7[most used lineup]:::new
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

Read the lineup out of every run, not only out of runs that saved a pair. Group equal lineups, and rank them by how
often they ran, with the newest run breaking ties. The start screen offers several of them, labeled `used`, above the
suggestions, and opens on the top one when no flag, profile, or config pair names a lineup. The rating no longer filters
history. It only breaks ties, because a lineup a person trusts for medium work is a better guess for high work than a
model nobody has run. A lineup is dropped when its harness is missing or its exact model is no longer in the discovered
list.

This beats a pinned favorite in config because most people never write one, and the data already shows what they use. It
beats tuning the ranking because the ranking has no signal about a person's habits, and more rules would not add one. It
beats a separate history file because run state is already the record, and a second copy can disagree with it.

`complexity: medium` fits because the change reads old run records in several shapes, must group lineups that differ
only in name or tier spelling, and touches the start plan, the pair sources, and the screen's opening rule. `risk: low`
fits because a wrong default is visible on the start screen before a run spends anything, the run itself is unchanged,
and the resolve and ranking rules are pure functions that unit tests cover well.

The glossary edit is needed because the start plan's pair sources name `last used`, and that source becomes `used`.
