---
id: adr-usage-breakdown
title: Break down run usage by token kind, model, and role
type: decision
summary: Carry the detail the runner already has, add the cache-write count and a per-model split to the usage record, and draw the breakdown in the panel and the TUI.
area: runs
closed: "2026-11-11"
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

## Consequences

Spend and token drivers are immediately visible. Runs break down tokens into fresh input, cache read, cache write, and
output across status, summary, panel, and TUI. Model costs are disentangled: runs mixing models show each model's share
of total tokens and spend. Per-phase and run-wide role shares show the fraction of active time and cost spent on review
versus work. Prompt cache hit rates point directly to cache-busting prompts, and cost per finished task spots runaway
phases. Views stay strictly in sync because all derivations live on `orchestrate.Usage` and feed onto the wire.

Usage record shape carries additional breakdowns (`Models` map and `CacheWriteTokens`), slightly increasing serialized
checkpoint size in `state.json`. Multiple models in a single turn emit multiple `EventUsage` events rather than a single
event, though total card counters remain identical.

We would revisit TUI drawer height clipping: runs with many models and roles can exceed drawer height limits (3 to 10
rows). A shared scroll mechanism for drawer panes would help both Activity and Usage.

## Alternatives considered

- **A model field on every `harness.Usage` stream note:** Rejected because headless Claude Code streams cost in a
  separate note without tokens. Tagging notes individually would split cost and tokens into different buckets. Headless
  turns instead group by the role's configured model.
- **Changing `Result.Usage` to a slice:** Rejected to preserve backward compatibility across all runner and orchestrate
  tests. Added `Result.ByModel []Usage` beside the sum.
- **Separate usage helper package:** Rejected because derivations operate on `orchestrate.Usage` and are closely coupled
  to its semantics. Placing methods directly on the type keeps the module deep and interface clean.
- **Displaying usage in Herdr's left sidebar:** Rejected because Herdr's sidebar mods (`agents` and `spaces`) only read
  agent status and title without mod extension seams. Duplicating or hacking title text creates unnecessary upkeep.
- **Tool-kind execution timing:** Rejected as a non-goal because only Claude logs have per-tool timestamps. Partial or
  half-working splits across harnesses add cognitive load.

## Implementation notes

- **Partial pricing lower bound:** When a turn includes both priced and unpriced models, the sum retains the priced
  models' cost and sets `HasCost: true` so the total is a dependable lower bound rather than dropping to $0.
- **Cache write reporting limitation:** Only Claude Code reports prompt cache writes; other harnesses report zero. For
  non-Claude harnesses, writes stay counted within fresh input, which may depress reported cache hit rate.
- **Headless model attribution:** Headless runs group by the role's configured model from the turn spec. Internal model
  switches or subagent calls in a headless session bucket under the configured model.
- **Model row token count:** Model rows in the summary, panel, and TUI show total tokens (`InputTokens + OutputTokens`,
  via `TotalTokens()`), matching the familiar `tok` convention while token kinds are detailed above.

## Follow-ups

- **Shared drawer scrolling in TUI:** Add scrolling or paging to drawer panes so tall runs with extensive models and
  roles do not clip the bottom of the table.
