# Close-out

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
- **Harder:** History depends on run shapes. A new saved shape that `lineupFromRun` does not understand yields no
  lineup and is skipped silently, so a run-shape change needs a check there.
- **Harder:** A lineup used heavily early in the 50-run window keeps winning until it ages out. There is no pin or
  clear, so a stale habit is visible but not removable.
- **Revisit:** Whether age should weigh as well as count inside the window. Age-weighted counts were rejected for
  simplicity, but a long-lived habit and a recent burst rank the same today.
- **Revisit:** Whether history should learn from outcomes. This counts use, not which pairs passed review.

## Alternatives considered

- **Store history in a new file.** Rejected because run state already records every lineup. A second copy can drift
  from it, and a fresh file would start empty on an existing machine.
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
- **Rank by outcome, not only use.** Track which lineups pass the review gate and let that break ties among equally
  used lineups, instead of counting starts alone.
- **Show why a run contributed no lineup.** Surface the skipped-run count, or the reason a run was skipped, so a
  maintainer can spot an unknown run shape without reading the store by hand.
