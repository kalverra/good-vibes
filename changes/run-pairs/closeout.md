# Close-out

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
