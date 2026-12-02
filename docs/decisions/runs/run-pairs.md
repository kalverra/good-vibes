---
id: adr-run-pairs
title: Start a run from a suggested worker and reviewer pair
type: decision
summary: Make the suggested worker and reviewer pair the unit a person picks at run start.
touched:
    - GLOSSARY.md
    - good-vibes.toml
    - internal/cli
    - internal/config
    - internal/orchestrate
    - internal/templates/files
    - internal/tui
    - rumdl.toml
related:
    - commands
    - config
    - glossary
    - herdr
    - implement-sessions
    - markdown
    - orchestrated-runs
    - run-state
area: runs
closed: "2026-11-25"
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

## Overview

A **pair** — one worker and its reviewers — is now the unit a person picks to start a run. Config maps ratings to named
pairs, run history remembers the pair a rating last used, and ranked suggestions fill the gap when neither answers. The
start screen opens on that pair with the header focused, so `enter` starts the run, and non-blocking warnings sit under
the review line. The pair is saved with the run and its final gate, so `status`, `--print`, and a resume report the same
lineup.

```mermaid
flowchart LR
  CFG["implement.pairs<br/>+ rating_pairs"] --> RES
  PRO["profile pair"] --> RES
  FLG["--pair"] --> RES
  HIS["last pair for<br/>this rating"] --> RES
  CAT["catalog: installed models,<br/>price, IQ"] --> SUG["SuggestPairs<br/>up to three, ranked"]
  SUG --> RES["ResolvePairs<br/>flag, profile, config,<br/>history, suggested"]
  RES --> SCR["start screen<br/>pair selected, header focused"]
  CAT --> WARN["PairWarnings<br/>never block"]
  SCR --> WARN
  SCR -->|enter| RUN[start]
  SCR -.->|rare| EDIT["edit the pair<br/>or one phase"]
  RUN --> STATE["state.json pair record<br/>name, worker, reviewers,<br/>rating, source"]
  STATE -.-> HIS
  classDef new stroke-width:3px
  class SUG,WARN,SCR,RES,STATE new
```

## Consequences

- **Easier:** the common run — one worker, one final reviewer — is one choice and one keystroke, from the CLI and the
  Herdr **Run** button alike, instead of three editors and a final gate row.
- **Easier:** a person maps a rating to a lineup once. The change's higher complexity or risk picks it, so the roster no
  longer mixes a worker from one axis with reviewers from another.
- **Easier:** a run with no config pair still starts from something sensible, and the pair last used for the same rating
  comes first, so a repeat run needs no setup.
- **Easier:** a weak reviewer, a self-reviewing worker, a same-family pair, a high-risk run with no reviewer, or a model
  that is not installed now says so before the run spends a budget, and never stops the start.
- **Easier:** phase rows no longer advertise reviewers that change cadence will not run, and the final gate records
  `reviewers from pair` when the pair supplied them.
- **Harder:** configs that set `implement.complexity.<level>.worker`, `implement.risk.<level>.reviewers`, or
  `implement.risk.<level>.final.reviewers` stop loading until they move to `implement.pairs` and
  `implement.rating_pairs`.
- **Harder:** a lineup that varies by phase must be built by hand on the phase rows; rating maps can no longer express
  it, and the pair is the only thing they select.
- **Harder:** pair resolution now has five sources with five labels. The screen, `--print`, `status`, and the saved
  record must agree, and a new source needs an entry in the shared label mapping.
- **Harder:** warnings are only as good as the catalog. Without a quality key they fall back to tier order, and with no
  discovery data they say nothing about whether a model exists.
- **Revisit:** whether the IQ floors, the 5-point reviewer margin, and the `fast` / `mid` / `top` tier fallback still
  pick good pairs now that they run on every start.
- **Revisit:** whether the newest saved pair for a rating should outrank config. A one-off run-wide edit becomes the
  next run's default for that rating.

## Alternatives considered

- **Keep the per-axis rating maps and add a pair on top.** Two ways to set the worker by rating would disagree, and no
  run in this repo used a mixed roster. The per-phase roster stays for the rare mix, but ratings now choose one pair.
- **History before config.** Config is what a person wrote on purpose; history should fill a gap, not override a
  deliberate mapping.
- **Score models with an LLM.** The rule compares a few numbers, so code applies it for free on every start and a bad
  pick is reproducible.
- **Probe each model with a test call.** It spends money and time on every start. The discovered model list is enough to
  catch a typo or a removed model.
- **Save more profiles instead of adding pairs.** A profile bundles every run setting, while the choice a person makes
  each run is only the lineup. Pairs keep that choice small, and a profile can still name one.
- **Suggest from every discovered model.** Long lists, such as OpenCode's, would flood the ranking with models that have
  no price or score. Candidates need one of the two, plus configured tier favorites.
- **Rewrite the start screen around a pair editor.** The existing role form already edits any lineup; pairs only add a
  starting point and a header line, so the editor and its per-phase escape hatch stay.
- **Refuse to start on a bad pair.** A pair can be unusual on purpose, and a wrong warning would block a run the person
  already chose. Warnings stay advisory and always name what looks off.

## Implementation notes

- The design named `PairWarnings(pair, candidates, rating, risk)`. The shipped signature takes a `PairWarningInput`
  struct: the harness install and model-list checks need discovery data that candidates do not carry, and no rule reads
  the rating.
- The design only spoke of a profile-level `pair`. Config also accepts `implement.pair`, because a profile overlays its
  keys onto `implement.*`. A project-level `implement.pair` therefore reports `from profile`, and validation covers the
  merged value.
- Pair choices sit in the former `by rating` slot after single session, not before the plain orchestrated choice as the
  approach prose said. A config, history, or suggested pair opens only an orchestrated run; a configured session keeps
  its single-session start. A flag or profile pair still opens regardless.
- A suggestion's reason is not saved. `Pair` and `PairRecord` carry a non-saved `Reason` field so the header can show
  it, and the saved schema keeps only name, worker, reviewers, rating, and source.
- `PairInput` also carries the set of installed harnesses, because history cannot check installation from priced and
  scored candidates alone: a saved pair may name a harness with neither.
- `--print` uses the same `warning:` lines as a run without a terminal, so both output paths share one format. A run
  started with `--no-pick` on a terminal prints no pair warnings.
- Warnings exist only for a resolved pair. A plain orchestrated lineup whose reviewers a person emptied shows no
  high-risk-without-reviewer line, and the final gate still inherits reviewers only from change-cadence phases.
- `--print` builds suggestion candidates from the cached catalog only, so an empty cache leaves configured favorites as
  the only possible suggestions. `PairCandidates` also treats a favorite as available when discovery never probed its
  harness, so an offline screen can offer a model it cannot check.
- The model-list warning skips a tier role whose concrete model only the catalog knows, because the config-side role
  carries no model id.
- The All phases row takes its cadence from the first phase. A mixed roster whose first phase is change cadence hides
  the row's reviewers even when a later phase reviews.
- The markdown guards were adjusted around the change: `rumdl` now excludes testdata, prompt sources, scaffold
  templates, and handoff folders from its fixing pass, and the architecture prose cap rose to 25 lines with the commands
  budget at 700. The handoff exclusion exists because handoff headings quote design tasks and cannot wrap.

## Follow-ups

- Propose pair warnings for a plain orchestrated lineup, starting with a high-risk change and no reviewer, since a
  person can empty the reviewers without ever choosing a pair.
- Propose printing pair warnings under `--no-pick` on a terminal, so a scripted start can see the same advice as an
  interactive one.
- Propose deriving the All phases row cadence from every phase, so a mixed roster whose first phase is change cadence
  still shows the reviewers a later phase runs.
- Propose building `--print` suggestions from a full catalog, or refreshing it first, so an empty cache does not reduce
  suggestions to configured favorites.
- Propose marking a tier favorite as unknown while discovery has not probed its harness, so an offline screen does not
  present it as installed.
- Propose a warning when a tier role resolves to a model that only the catalog knows, so the harness model-list check
  can judge it.
- Propose a way to clear or pin the last-used pair for a rating, since a one-off run-wide edit becomes the next run's
  history default.
- Propose a way to see and pick a pair beyond the start screen, such as on the dashboard, since a running resume keeps
  its saved pair and cannot switch by rating.

## Docs checked

- docs/guides/markdown.md — updated
