---
slug: run-pairs
status: implementing
created: "2026-11-25"
accepted_by:
    - adam
accepted_at: "2026-11-25T16:31:32Z"
complexity: medium
risk: medium
amends:
    - architecture
    - glossary
---

# Start a run from a suggested worker and reviewer pair

## Context

Almost every orchestrated run here has the same shape: one worker for every phase and one reviewer at the final gate.
The start screen is built for the general case instead.

The 78 run folders in this repo show it:

- 70 have a phase roster. All 70 used one worker across every phase. None used a mixed roster.
- 54 reviewed only at the final gate (`change` cadence).
- Four pairs cover more than half the runs: DeepSeek V4.1 Flash + Sonnet 5.5 (16), OpenCode `mid` + Sonnet 5.5 (10),
  Gemini Hydrogen + Gemini Neon (9), DeepSeek V4.1 Flash + Opus 5.5 (5).
- Saved rosters often name a phase reviewer that never ran, because the final gate had its own reviewer. The screen
  asked for a choice that did nothing.

To start that common run, a person opens the worker editor, then the reviewer editor, then moves to the final gate row
and sets its reviewer again. The `by rating` style was meant to remove this, but it maps each axis per phase: complexity
picks the worker, risk picks the reviewers. It can produce a mixed roster nobody asked for, and it cannot express
"DeepSeek builds, Opus reviews, for high-risk work" as one choice.

Nothing checks the pair either. A reviewer weaker than its worker, or the same model reviewing its own work, starts
without a word. The picker already has the data to notice: discovered models, provider prices, and the Artificial
Analysis Intelligence Index when a key is set.

```mermaid
flowchart LR
  BTN[herdr Run button or CLI] --> SS[start screen]
  SS --> W[edit worker]
  W --> R[edit phase reviewer<br/>unused at change cadence]
  R --> FG[move to final gate row]
  FG --> FR[edit final reviewer]
  FR --> GO[start]
```

## Goals and non-goals

**Why now:** this is the path a person takes on every run, from the Herdr panel and the CLI alike. Each extra step is
paid on every change, and a bad pair costs a whole run before anyone notices.

**Success looks like:**

- A **pair** is one named choice: a worker and a final reviewer, applied to the whole run.
- A person maps pairs to ratings once, for example `high` → DeepSeek + Opus. A change picks its pair from its highest
  complexity or risk rating.
- With no pair configured, the start screen suggests two or three from the harnesses and models on this machine, ranked
  by quality, price, and model diversity. The pair last used for the same rating comes first.
- The common run starts with one keystroke: the screen opens with the pair selected and `enter` starts it. The Herdr
  **Run** button lands on the same screen.
- Non-blocking warnings appear beside the pair when it breaks the guidance:
  - the reviewer scores clearly below the worker;
  - the worker and reviewer are the same model, or the same model family;
  - a high-risk change has no reviewer;
  - a model in the pair is not available on this machine.
- A warning never stops a run. It says what is off and why it matters in one line.
- Phase rows show no reviewer that will not run.

**Non-goals:**

- Removing per-phase lineups. The phase roster stays for the rare mixed run.
- Calling the Intelligence Index a coding score, or adding a new quality source.
- Choosing a pair with an LLM. The ranking is a rule in code.
- Landing, signing, and conflicts after the run. That is `ship-runs`.

## Decision

```mermaid
flowchart LR
  subgraph Before
    B1[start screen] --> B2[edit worker]
    B2 --> B3[edit phase reviewer]
    B3 --> B4[edit final reviewer]
    B4 --> B5[start]
    BR[by rating:<br/>complexity → worker per phase<br/>risk → reviewers per phase] -.-> B1
  end
  subgraph After
    A0[config pairs by rating]:::new --> A1
    AH[run history: last pair per rating]:::new --> A1
    AQ[discovered models, price, IQ] --> AS[suggest pairs]:::new
    AS --> A1[start screen<br/>pair selected]
    A1 --> AW[warnings, non-blocking]:::new
    A1 -->|enter| A2[start]
    A1 -.->|rare| AR[edit pair or a phase]
  end
  classDef new fill:#d4f4dd,stroke:#2a7
```

Make the pair the unit a person picks. Config maps ratings to pairs, run history remembers the last pair per rating, and
the suggester fills the gap when neither has an answer. The start screen leads with that pair and starts on `enter`.
Pair warnings are plain rules over data the picker already loads: quality score, model id, model family, and
availability. Without a quality key they fall back to the tier order and never claim a score they do not have.

Pairs replace the per-axis worker and reviewer mapping in `[implement.complexity]` and `[implement.risk]`. Round
budgets, review cadence, and final gate settings stay mapped by rating as today. This breaks configs that set workers by
complexity, which PoC status allows, and it removes the mixed roster that nobody used.

This beats saving more profiles because a profile bundles every run setting, while the choice a person makes on each run
is only the pair. It beats an LLM recommender because the guidance is a few comparable numbers, and code can apply it
for free on every start.

`complexity: medium` fits because the work spans config, run history, the quality catalog, the start screen, and the
final gate lineup, and it must keep resume and the per-phase roster correct. `risk: medium` fits because a wrong pick is
visible before the run starts and warnings never block, but start screen behavior is only partly covered by tests and a
wrong default spends a run's budget on the wrong models.
