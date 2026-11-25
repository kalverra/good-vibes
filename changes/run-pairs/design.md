# Design: Start a run from a suggested worker and reviewer pair

## Context

The run's agents come from four places today:

- `internal/config/config.go` holds `ImplementConfig.Complexity map[string]ComplexityConfig{Worker, MaxRounds}` and
  `Risk map[string]RiskConfig{Reviewers, ReviewCadence, Final}`. `validateComplexity` and `validateRisk` check the
  levels.
- `orchestrate.buildRatingRoster` (`startplan.go`) is the only reader of the rating worker and reviewers. It parses a
  worker per phase from complexity and reviewers per phase from risk, then overlays the risk `Final` block.
- `orchestrate.PlanStart(StartInput)` builds the start choices in order: single session, `by rating` (when a rating
  matched), orchestrated, then each profile. `selectInitialChoice` prefers `by rating`.
- The final lineup (`FinalLineup{Worker, Reviewers, MaxRounds, ReviewersFrom}`) takes `implement.final.reviewers` when
  set, otherwise the last change-cadence phase's reviewers (`ReviewersFrom = "run"`).

The start screen is `roleForm` in `internal/tui/form.go`. It opens on the agents pane with run scope. `enter` edits the
role under the cursor, and only `s` or `ctrl+s` submits. The header cycles styles with `←/→` while it has focus. The
**All phases** row's `runPills` still shows reviewers at change cadence, though phase rows hide them.

Model data reaches the form as `tui.Catalog`, built by `cli.catalogFor`: cached data first, then a background refresh of
`discover` (installed harnesses and their model lists), `pricing` (per-provider price and human name), and `quality`
(`Score{Creator, Intelligence()}` when a key is set). `Catalog.QualityFor(role)` matches a role to a score. Model family
exists only as `Score.Creator` and the color keywords in `model_display.go`.

Runs record `roster`, `final`, `profile`, and `settings` in `state.json`, but no rating and no pair. Nothing checks that
a model exists in its harness, only that the harness is installed. The Herdr **Run** button runs
`good-vibes implement <slug>` with no flags, so it lands on the start screen.

```mermaid
flowchart LR
  CX[implement.complexity.level.worker] --> BRR[buildRatingRoster]
  RK[implement.risk.level.reviewers] --> BRR
  BRR -->|per phase| ROSTER[roster]
  RKF[implement.risk.level.final] --> FIN[final lineup]
  ROSTER --> FORM[roleForm]
  FIN --> FORM
  CAT[tui.Catalog] --> FORM
```

## Approach

### Pair config

A **pair** is a worker and its reviewers, applied to the whole run. Pairs are named in config, and one table maps
ratings to them:

```toml
[implement.pairs.flash]
worker = "opencode@fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017"
reviewers = ["claude@claude-sonnet-5-5"]

[implement.pairs.deep]
worker = "opencode@fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017"
reviewers = ["claude@claude-opus-5-5"]

[implement.rating_pairs]
low = "flash"
medium = "flash"
high = "deep"
```

`ComplexityConfig.Worker`, `RiskConfig.Reviewers`, and `RiskConfig.Final.Reviewers` go away. Validation rejects them
with one message that names `implement.pairs` and `implement.rating_pairs`. `MaxRounds` by complexity, and
`ReviewCadence` and the other `Final` keys by risk, stay. `rating_pairs` keys must be rating levels, and each value must
name a pair defined in some config layer.

A profile may also set `pair = "<name>"`. That keeps profiles the bundle of every run setting, with the pair as one of
those settings.

### The change's rating and the pair source

The change's **pair rating** is the higher of its effective complexity and risk (`change.EffectiveRatings`). A change
with no ratings has no pair rating.

`orchestrate.ResolvePair` picks the run's pair in a fixed order. It records the source so the screen and `--print` can
say where it came from:

```mermaid
flowchart TD
  F{--pair flag?} -->|yes| FLAG[source: flag]
  F -->|no| P{profile sets pair?}
  P -->|yes| PROF[source: profile]
  P -->|no| C{rating_pairs maps the pair rating?}
  C -->|yes| CFG[source: config]
  C -->|no| H{a past run of this rating saved a pair<br/>whose harnesses are installed?}
  H -->|yes| HIST[source: last used]
  H -->|no| S{Suggest returns any?}
  S -->|yes| SUG[source: suggested]
  S -->|no| BASE[no pair: plain implement roles]
```

History reads `Store.List()` newest first and takes the first run whose saved `pair.rating` matches. Runs from before
this change have no `pair` record and are skipped, so history starts empty and fills as runs save pairs.

### Applying a pair

The pair replaces `buildRatingRoster`'s worker and reviewer logic. Every phase gets the pair's worker and reviewers.
Phase cadence still comes from `risk.<level>.review_cadence` per phase, so a phase-cadence phase reviews with the pair's
reviewers. The final lineup takes the pair's reviewers with a new `ReviewersFrom = "pair"`, so a later run-wide edit of
the reviewers in the form updates the final gate too. The final worker keeps today's rule. `MaxRounds` and the risk
`Final` overlay still apply.

`state.json` gains one record:

```go
type PairRecord struct {
    Name      string `json:"name,omitempty"` // empty for a suggested or edited pair
    Worker    Role   `json:"worker"`
    Reviewers []Role `json:"reviewers"`
    Rating    string `json:"rating,omitempty"`
    Source    string `json:"source"` // flag | profile | config | history | suggested | edited
}
```

When a person edits the worker or reviewers on the start screen in run scope, the saved pair is the edited one, with
`Source = "edited"`. History then offers the person's own choice next time. Editing a single phase leaves the pair
record alone.

### Suggestions

`orchestrate.SuggestPairs(cands []PairCandidate, rating string) []Pair` is a pure function. The CLI builds the
candidates from `tui.Catalog`: favorites (configured tiers) of installed harnesses, plus discovered models that have
both a price and a quality score. That keeps long discovered lists, such as OpenCode's, from flooding the ranking.

```go
type PairCandidate struct {
    Role   Role
    Name   string  // human name
    Family string  // quality Creator, else the model-name keyword
    IQ     float64 // 0 when unknown
    Price  float64 // blended $/Mtok, 0 when unknown
    Tier   string  // fast | mid | top when it came from a tier, else ""
}
```

The rule, with every constant named in code and tested:

1. **Worker.** Keep candidates at or above an IQ floor for the rating. The floor is a fixed percentile of the known
   scores: low takes any, medium takes the median, high takes the 60th percentile. Rank by price ascending.
2. **Reviewer.** For each worker, take candidates with IQ at least the worker's minus a small margin, from a different
   family. Rank by IQ descending, then price. If no other family qualifies, allow the same family with a different
   model, and let the warning say so.
3. Return up to three pairs: the cheapest worker with its best reviewer, the cheapest worker with its cheapest
   qualifying reviewer, and the strongest worker with its best reviewer. Duplicates collapse.

Without quality data, the rule falls back to tiers: worker `fast` for low and `mid` otherwise, reviewer `top` on a
different installed harness when one exists. Each suggested pair carries a short reason, for example
`cheapest worker over the high floor · reviewer +9 IQ, other family`.

A `Family(harness, model, score)` helper moves the keyword list out of `modelColor` so color and family read one table.

### Warnings

`orchestrate.PairWarnings(PairWarningInput) []Warning` is pure and never blocks. The input carries the pair, the
catalog's candidates, what discovery found for each harness it probed, and the change's risk. Each warning is one line:

| Rule | Text |
|---|---|
| reviewer IQ below worker IQ minus the margin | `reviewer scores below the worker (IQ 52 < 61); it may miss the worker's mistakes` |
| no IQ, and reviewer tier below worker tier | `reviewer tier (mid) is below the worker tier (top)` |
| same model id | `the worker reviews its own work; it shares the same blind spots` |
| same family, different model | `worker and reviewer are both <family>; a different family catches more` |
| max risk `high` and no reviewer | `high-risk change with no reviewer; only verify checks it` |
| harness not installed | `<harness> is not installed` |
| model missing from a non-empty discovered list | `<model> is not in <harness>'s model list` |

The start screen draws them in the warning tone under the header's Review line. `--print` lists them, and a run without
a terminal prints them as `warning:` lines before starting. A dismissed warning does not exist; they are cheap to read
and re-derived on every edit.

### Start screen

```mermaid
stateDiagram-v2
  [*] --> Header: initial choice is a pair
  [*] --> Agents: any other choice (as today)
  Header --> Header: ←/→ cycles pairs, styles, profiles
  Header --> Started: enter or s
  Header --> Agents: tab
  Agents --> Editor: enter edits the role
  Agents --> Started: s
  Editor --> Agents: confirm or esc (pair becomes edited)
```

- Each resolved pair becomes a `StartChoice` labeled `Pair · deep · last used` or `Pair · suggested`. Config pairs, the
  last-used pair, and suggestions all appear in the resolve order in the former `by rating` slot, before the plain
  orchestrated and profile choices; single session stays first. The `by rating` choice goes away.
- When the initial choice is a pair, the form opens with header focus. `enter` in the header submits; `enter` elsewhere
  keeps its current meaning. `s` still submits from anywhere.
- The header adds a `Pair:` line with the worker and reviewer names, the source, and the suggestion reason. The warning
  lines follow the Review line.
- `runPills` hides reviewers at change cadence, as `phasePills` already does.
- The Herdr **Run** button needs no change: it lands on this screen, and `enter` starts.

### Rejected options

- **Keep rating maps per axis and add a pair on top.** Two ways to set the worker by rating would disagree. No run used
  a mixed roster.
- **History before config.** Config is what a person wrote on purpose. History fills the gap when they wrote nothing.
- **Score models with an LLM.** The rule compares a few numbers, so code does it on every start for free.
- **Probe each model with a test call.** It spends money and time on every start. The discovered model list is enough to
  catch a typo or a removed model.

## Verification

- `make check` (unit tests, lint, docs lint).
- Config: rejects `implement.complexity.high.worker` and `implement.risk.high.reviewers` with the pairs message; rejects
  a `rating_pairs` value with no pair; merges `pairs` by name across layers.
- `ResolvePair`: a table test over flag, profile, config, history, suggestion, and none, including a history run whose
  harness is no longer installed and runs with no `pair` record.
- Roster: a three-phase change rated `high` gets the `deep` pair on every phase and in the final lineup with
  `ReviewersFrom = "pair"`; a run-wide reviewer edit moves the final gate; a single-phase edit does not change the pair
  record.
- `SuggestPairs`: fixed candidate sets cover the IQ floor per rating, other-family preference, the same-family fallback,
  duplicate collapse, and the tier fallback with no quality data.
- `PairWarnings`: one case per row of the table, plus a clean pair with no warnings.
- Start screen: opens with header focus on a pair, `enter` submits the pair's roster, `←/→` cycles pairs, an edited
  reviewer shows `edited`, warnings redraw after an edit, and the All phases row hides change-cadence reviewers.
- End to end in this repo: set two pairs and `rating_pairs`, run `good-vibes implement <slug> --print` on a high-rated
  change, and confirm the pair, its source, and warnings; start one real run from the Herdr **Run** button with `enter`,
  then confirm `state.json` holds `pair` and the next start shows it as last used.

## Risks

- **A config that sets workers by rating stops loading.** The error names the replacement keys, and PoC status allows
  the break. This repo's own config needs the same edit in the first phase.
- **Bad suggestions spend a run on the wrong models.** The pair, its reason, and warnings are on screen before `enter`.
  The rule is deterministic and table-tested, so a bad pick is reproducible.
- **Stale quality data or a wrong match.** `quality` already refuses ambiguous matches; an unmatched model has IQ 0, so
  it is dropped from IQ ranking and its warnings fall back to tiers.
- **`enter` starts a run by accident.** Only when the header has focus, which happens only when the initial choice is a
  pair. The header shows the full plan above the cursor.
- **Final gate inheritance drifts.** `ReviewersFrom = "pair"` is a new value beside `final` and `run`; resume and
  `recomputeFinalAfterEdit` get tests for it.

## TODO

### Phase 1: Pairs replace rating workers and reviewers

Complexity: medium (config, start plan, roster, final inheritance, and run state must agree on one new seam) Risk:
medium (breaks rating configs on purpose; resume and final inheritance are covered by unit tests only)

- [x] Add `implement.pairs`, `implement.rating_pairs`, and profile `pair`; reject the removed rating `worker`,
      `reviewers`, and `final.reviewers` keys with one message naming the new keys; replace `buildRatingRoster`'s worker
      and reviewer logic with the pair, add `ReviewersFrom = "pair"`, and move this repo's config to pairs. Update
      `docs/reference/config.md` and the styles section of `docs/concepts/orchestrated-runs.md`, and add the **Pair**
      term to `GLOSSARY.md`.
- [x] Add `ResolvePair` for flag, profile, and config sources, the `--pair <name>` flag, and the `pair` record in
      `state.json`, saved as `edited` after a run-wide edit; show the pair and its source in `--print` and `status`.
      Update `docs/reference/run-state.md` and `docs/reference/commands.md`.

### Phase 2: Last-used and suggested pairs on the start screen

Complexity: medium (history, catalog candidates, and the form's focus model meet; the ranking rule must stay
deterministic) Risk: medium (start screen behavior is only partly covered by TUI tests, and a bad default spends a run)

- [x] Add the history source and `SuggestPairs` with `PairCandidate` built from `tui.Catalog`, move the family keywords
      into a shared `Family` helper, and list each resolved pair as a `StartChoice` in resolve order in place of
      `by rating`.
- [x] Open the form with header focus when the initial choice is a pair, let `enter` in the header submit, add the
      `Pair:` header line with source and reason, and hide change-cadence reviewers in `runPills`. Update the picking
      agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in `docs/guides/herdr.md`.

### Phase 3: Pair warnings

Complexity: low (pure rules over data the catalog already loads, following the existing warning tone) Risk: low
(warnings never block; each rule is a table test)

- [x] Add `PairWarnings` with the IQ, tier, same model, same family, high risk without reviewer, missing harness, and
      missing model rules; draw them under the Review line, list them in `--print`, and print them as `warning:` lines
      on a run without a terminal. Document the rules in `docs/concepts/orchestrated-runs.md`.

## Reviews

- [x] Final review: claude@claude-sonnet-5-5
