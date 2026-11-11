---
slug: usage-breakdown
status: designed
created: "2026-11-11"
effort: easy
---

# Break down run usage by token kind, model, and role

## Context

A run's usage is one number per slice: active time, spend, and two token counts. That tells you the run was expensive.
It doesn't tell you why.

- **Tokens are lumped.** The record keeps input, output, and cache-read tokens, and cache-read is already inside input.
  The panel shows `980k in / 12k out`. The TUI shows one `tok` total. Cache writes are read from the harness and then
  dropped, so you can't see whether the cache is working.
- **Models are invisible.** A run's lineup mixes models: a strong worker, cheaper reviewers. Spend is one total. You
  can't tell which model costs what.
- **Time is one clock.** Each role records its own active time, but no view shows how a phase's time splits between the
  worker and the reviewers.

Today's shape:

```mermaid
flowchart LR
    Ledger[harness session log<br/>per-model tokens, cache read + write] --> Runner
    Runner -->|sums models, drops cache write| Usage[usage record<br/>in / out / cache-read / cost / time<br/>by role]
    Usage --> Feed[status feed]
    Feed --> Panel[panel: in / out, $]
    Feed --> TUI[TUI: tok total, $]
```

The data is mostly there. The views drop it.

## Goals and non-goals

**Why now:** the Herdr runner now records real tokens and spend, so the numbers are trustworthy. The next question is
what to change: a cheaper reviewer, a different cadence, a prompt that busts the cache.

**Success looks like:**

- Tokens read as fresh input, cache read, cache write, and output, in the panel and the TUI.
- A run's spend is grouped by model, with each model's tokens.
- Each phase and the run show time and spend split by role, so you can see what review costs next to what the worker
  costs.
- Two cheap derived numbers: cache hit rate, and spend per finished task.
- `status --json`, `watch`, the panel, and the TUI agree, because the binary computes the breakdown and the views draw
  it.

**Non-goals:**

- Time by tool kind (reading, editing, running commands). Only Claude's log carries per-tool timestamps. The other
  harnesses would each need their own reader, and a half-working split is worse than none. A follow-up can take it if a
  harness exposes the data.
- Time by validation check. The `live-run-view` change already puts per-check time in the feed. This change leaves it
  there.
- Rework share (cost of rounds after the first). It needs usage tagged by round, which the record doesn't hold.
- Numbers in Herdr's left sidebar. See the decision.
- Changing how usage is collected, priced, or checkpointed.

## Decision

Carry the detail the runner already has, add the cache-write count and a per-model split to the usage record, and draw
the breakdown in the panel and the TUI. Compute every derived number (fresh input, hit rate, spend per task, role share)
in the binary and send it in the feed, so no view does its own math.

```mermaid
flowchart LR
    subgraph Before
        direction LR
        R1[runner] -->|one sum per turn| U1[usage: in, out, cache-read, cost<br/>by role]
        U1 --> V1[panel: in / out<br/>TUI: tok total]
    end
    subgraph After
        direction LR
        R2[runner] -->|per-model, cache write kept| U2[usage by role + model<br/>fresh, cache read/write, out, cost]
        U2 --> F2[feed adds hit rate,<br/>spend per task, role share]
        F2 --> V2[panel + TUI: token kinds,<br/>model table, role split]
    end
```

**Before:** the runner folds every model in a turn into one sum, and drops cache writes. Views show total in, out, and
cost. **After:** the usage record keeps cache writes and a per-model entry beside the per-role one. The feed carries the
breakdown. The panel's telemetry strip gains a token split and a hover or expandable table for models and roles. The TUI
shows the same split on the run header and the phase detail.

**More ideas, kept because each is derived from data we hold:**

- **Cache hit rate.** Cache read over input. A low rate says the prompt keeps changing.
- **Spend per finished task.** Phase spend over tasks done. It points at the phase that ran away.
- **Role share.** What fraction of a phase's spend and time went to review. It is the number you need to pick a review
  cadence.

**Left-side panel in Herdr.** Not possible without a clone, and not worth one. The left sidebar is Herdr's own `agents`
and `spaces` mods. They read an agent's status, app, and title, and nothing else. The OSC message line where good-vibes
puts the phase and task never reaches them, and a mod can't add a row to them. Cloning those mods means owning their
upkeep for a number that fits the good-vibes panel better. The good-vibes panel is already where the usage strip lives,
and the layout decides which side it sits on, so this change puts the breakdown there. Stuffing spend into the terminal
title would work, but it churns a field that tab names and the agents list also read, so we drop it.

**Why this way:**

- *Record each model's usage as the runner sees it, not the lineup's model per role.* The runner already gets tokens per
  model from the harness log. Grouping by a role's configured model needs no capture, but it mislabels spend when an
  agent runs sub-agents or switches models mid-session.
- *A second view of the same numbers in a new panel.* It repeats the telemetry strip and doubles the upkeep.
- *Tool-kind timing.* Dropped as a non-goal above.

**Why `easy`:** every piece follows an existing pattern. The usage record, feed wire type, and panel strip already carry
role usage, so this adds fields and a few derived values in the same shape. Each is checked with a unit test on the
feed. No state machine, no new capture path, and no cross-package invariant beyond keeping the feed and views in step.
