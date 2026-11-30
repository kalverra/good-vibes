---
id: adr-pair-history
title: Offer the lineups a person actually uses
type: decision
summary: Read the lineup out of every run, not only out of runs that saved a pair.
area: runs
closed: "2026-11-28"
touched:
    - GLOSSARY.md
    - internal/cli
    - internal/orchestrate
    - internal/tui
related:
    - change-lifecycle
    - commands
    - config
    - glossary
    - herdr
    - implement-sessions
    - orchestrated-runs
    - run-state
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

## Overview

The start screen now builds its pair list from every saved run instead of only from runs that wrote a pair record. It
derives each run's lineup, groups equal lineups under one key, ranks them by use inside the newest 50 runs, drops the
ones this machine cannot run, and opens on the most used lineup with a two-suggestion tail.

```mermaid
flowchart LR
  subgraph Before
    B1[saved run: pair record only] --> B2[newest run with the same rating]
    B2 --> B3[one history pair]
    B4[price and IQ ranking] --> B5[up to three suggestions]
    B3 --> B6[start screen]
    B5 --> B6
    B6 -->|opens on| B7[first suggestion when history is empty]
  end
  subgraph After
    A1[every saved run: pair, roster, Final, or Roles] --> A2[lineupFromRun]:::new
    A2 --> A3[group by lineupKey]:::new
    A3 --> A4[rank by use in the newest 50, drop unavailable]:::new
    A4 --> A5[up to three used lineups]
    A6[price and IQ ranking] --> A7[two-suggestion tail]
    A5 --> A8[start screen]
    A7 --> A8
    A8 -->|opens on| A9[most used lineup]:::new
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

## Consequences

- **Easier:** The start screen usually opens on the lineup a person already runs, so the common start needs no
  correction. Every past run counts, whatever choice started it, including runs from before pair records existed.
- **Easier:** A single unusual run no longer pushes out a lineup used many times. The rating only breaks ties, and the
  reason line (`ran in N of the last M runs`) shows why a lineup is offered.
- **Easier:** Used lineups are now checked against the installed harness and discovered model list, so a lineup whose
  model disappeared is not offered as history.
- **Harder:** History depends on run shapes. A new saved shape that `lineupFromRun` does not understand yields no lineup
  and is skipped silently, so a run-shape change needs a check there.
- **Harder:** A lineup used heavily early in the 50-run window keeps winning until it ages out. There is no pin or
  clear, so a stale habit is visible but not removable.
- **Revisit:** Whether age should weigh as well as count inside the window. Age-weighted counts were rejected for
  simplicity, but a long-lived habit and a recent burst rank the same today.
- **Revisit:** Whether history should learn from outcomes. This counts use, not which pairs passed review.

## Alternatives considered

- **Store history in a new file.** Rejected because run state already records every lineup. A second copy can drift from
  it, and a fresh file would start empty on an existing machine.
- **Keep reading only the saved pair record.** Rejected because pair records exist on 2 of 83 local runs, so history
  stays mostly empty and suggestions decide the default.
- **Tune the price and IQ ranking instead.** Rejected because the ranking has no signal about a person's habits. More
  ranking rules would still prefer a new model over a proven one.
- **A pinned favorite in config.** Rejected as the primary fix because most people never write one, while run state
  already shows what they use. Pinning stays a follow-up for the stale-habit case.
- **Resolve tiers to exact models for display.** Rejected because a person who picks `mid` wants whatever `mid` means
  next time. Only the group key and the availability check resolve.
- **Weigh counts by age.** Rejected for a fixed newest-50 window, which is easier to explain and to test.
- **Let history outrank config, flag, or profile.** Rejected because those choices are deliberate. History sits behind
  them and only supplies the opening default when they are absent.

## Implementation notes

- The plan made the reason line say `of the last 50 runs` even when the store held fewer. It now reports the window the
  store actually held, so five runs read `ran in 5 of 5 runs`.
- The plan scoped `Resolve` to the history group key and the availability check. That was too narrow: `ResolvePairs`'
  `add` dedupe also needed it, or a config pair spelled as a tier and a used lineup spelled as the same exact model
  showed up as two choices. `lineupKey` is now the single definition of "same lineup" for both grouping and dedupe.
- `PairInput.Installed` is gone, replaced end to end by `PairInput.Harnesses map[string]PairHarness`. A caller that
  still supplies harness names will not compile and must pass `Catalog.PairHarnesses()` and `Catalog.ModelFor`.
- A harness never probed, an empty model list, and a bare role all keep a lineup, matching the warning rules. A role
  whose tier `Resolve` cannot place keeps its saved spelling in the group key, so it does not merge with the harness
  default.
- `lineupFromRun` is the only code that knows the old and new run shapes. Mixed-roster runs and runs with no worker
  harness are skipped rather than errored, so a user whose run has no single lineup sees no history entry from it.
- The suggestion list is trimmed to two before the `add` dedupe. A used lineup that repeats one of the first two
  suggestions can therefore leave fewer than two suggestions on screen.
- A nil brief, as with pinned flags, still adds neither used lineups nor suggestions.

## Follow-ups

- **Pin or clear a lineup.** Add a config key or start-screen action to pin a lineup to the top or remove one from
  history, so a person can fix a stale habit inside the window.
- **Rank by outcome, not only use.** Track which lineups pass the review gate and let that break ties among equally used
  lineups, instead of counting starts alone.
- **Show why a run contributed no lineup.** Surface the skipped-run count, or the reason a run was skipped, so a
  maintainer can spot an unknown run shape without reading the store by hand.

## Docs checked

- docs/concepts/implement-sessions.md — still true: it names `catalog.go` only as a covered file and describes discovery
  and picking, and nothing it says touches `PairHarnesses` or the removed `InstalledHarnesses`.
  (claude@claude-sonnet-5-5)
- docs/guides/herdr.md — still true: its pair line says the screen opens with its header focused when the change
  resolves a pair, which holds now that a used lineup is the first pair, and nothing in it mentions `last used`.
  (claude@claude-sonnet-5-5)
- docs/reference/commands.md — still true: the `implement` flag text covers `--pair`, profiles, and `rating_pairs`, and
  makes no claim about history or the label. (claude@claude-sonnet-5-5)
