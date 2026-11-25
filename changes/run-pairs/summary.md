---
slug: run-pairs
run: 20261125-192901-run-pairs
outcome: done
generated: 2026-11-25T21:19:19Z
---

# Run summary: run-pairs

## Outcome

- Status: done
- Branch: run-pairs
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 2
- Duration: 16m37s
- Cost: $0.93
- Fresh input tokens: 224864
- Cache read tokens: 12372020
- Cache write tokens: 159739
- Output tokens: 71940

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 2044048 | $0.73 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 10784515 | $0.20 |

## Phases

### Phase 1: Pairs replace rating workers and reviewers

Tasks:

- [x] Add `implement.pairs`, `implement.rating_pairs`, and profile `pair`; reject the removed rating `worker`, `reviewers`, and `final.reviewers` keys with one message naming the new keys; replace `buildRatingRoster`'s worker and reviewer logic with the pair, add `ReviewersFrom = "pair"`, and move this repo's config to pairs. Update `docs/reference/config.md` and the styles section of `docs/concepts/orchestrated-runs.md`, and add the **Pair** term to `GLOSSARY.md`.
- [x] Add `ResolvePair` for flag, profile, and config sources, the `--pair <name>` flag, and the `pair` record in `state.json`, saved as `edited` after a run-wide edit; show the pair and its source in `--print` and `status`. Update `docs/reference/run-state.md` and `docs/reference/commands.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Pair config and roster

- Added `[implement.pairs.<name>]` with `worker` and `reviewers`, `[implement.rating_pairs]` mapping a level to a pair,
  and a `pair` setting that profiles overlay. Config validates pair names and that rating and profile pairs exist.
- Removed the per-level rating `worker`, `reviewers`, and `final.reviewers` keys. All three now fail with one message
  naming `implement.pairs` and `implement.rating_pairs`; risk-level finals use a new `RiskFinalConfig`.
- `buildRatingRoster` now takes the higher of the change's effective complexity and risk, maps it through
  `rating_pairs`, and applies that pair's worker and reviewers to every phase. Phase cadence and the risk `final.*`
  overlay still apply.
- Added `FinalReviewersFromPair = "pair"`; the final gate marks pair-inherited reviewers, and a run-wide edit of the
  pair's reviewers moves the final gate. The start screen, dashboard, and `--print` say `from pair`.
- Moved this repo's config to `flash` and `deep` pairs with `rating_pairs`, and updated `docs/reference/config.md`, the
  styles section of `docs/concepts/orchestrated-runs.md`, `internal/config/defaults.toml`, and the **Pair** glossary
  term.
- Gate fix: `rumdl` now skips testdata, prompt sources, and scaffold templates so its fixing pass cannot rewrite
  byte-identical fixtures. Wrapped prose raised the architecture prose cap to 25 lines and the commands budget to 700,
  and the proposal lists `architecture` and `glossary` in `amends` because the guards cover the reflowed high-level
  docs.

### Task 2: ResolvePair and run state

- Added `orchestrate.ResolvePair` with `flag`, `profile`, and `config` sources. The flag wins, then `implement.pair`,
  then `implement.rating_pairs` for the change's pair rating. `PairRecord` keeps the name, worker, reviewers, rating,
  and source.
- `PlanStart` now uses the resolved pair for the run roles and roster. A config pair keeps the `by rating` choice; a
  flag or profile pair adds a `pair <name>` choice and opens on it. `StartChoice` exposes `Pair` so the start screen
  carries it into the selection.
- Added `implement --pair <name>`. It implies an orchestrated run, rejects `--style session`, resumes, and explicit
  `--worker` / `--reviewer` / `--no-reviewers` flags.
- Runs save `pair` in `state.json`. A run-wide edit on the start screen replaces it with the edited worker and
  reviewers, an empty name, and `source: edited`; a single-phase edit leaves it alone.
- `--print` and `status` print `pair <name> (from <source>)` or `pair edited`. Updated `docs/reference/run-state.md` and
  `docs/reference/commands.md`.

### Phase 2: Last-used and suggested pairs on the start screen

Tasks:

- [x] Add the history source and `SuggestPairs` with `PairCandidate` built from `tui.Catalog`, move the family keywords into a shared `Family` helper, and list each resolved pair as a `StartChoice` in resolve order in place of `by rating`.
- [x] Open the form with header focus when the initial choice is a pair, let `enter` in the header submit, add the `Pair:` header line with source and reason, and hide change-cadence reviewers in `runPills`. Update the picking agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in `docs/guides/herdr.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add the history source and `SuggestPairs` with `PairCandidate` built from `tui.Catalog`, move the family keywords into a shared `Family` helper, and list each resolved pair as a `StartChoice` in resolve order in place of `by rating`.

- `orchestrate.ResolvePairs` now resolves a list in priority order: flag, profile, rating config, last-used history,
  then ranked suggestions. `PairInput` gained the run store, installed harnesses, and catalog candidates.
- History reads the newest run whose saved `pair.rating` matches and whose harnesses are still installed. Runs without a
  pair record are skipped.
- `SuggestPairs` ranks scored candidates by an IQ floor per rating, price for workers, and IQ then price for reviewers,
  preferring another family with a same-family fallback. A tier fallback handles catalogs with no IQ data.
- `tui.Catalog.PairCandidates` builds candidates from configured tier favorites plus discovered models with both a price
  and a quality score. `tui.Family` now owns the model-family keywords that `modelColor` and candidates share.
- `PlanStart` lists one `Pair · <name> · <source>` choice per resolved pair, in resolve order, where `by rating` used to
  be. `--no-pick` and `--print` take the first resolved pair.
- Gate fix: `rumdl` excludes `changes/**/handoffs/**` in both config copies, because handoff headings quote design tasks
  and cannot wrap, and the no-change guard already ignores handoff writes.

### Task 4: Open the form with header focus when the initial choice is a pair, let `enter` in the header submit, add the `Pair:` header line with source and reason, and hide change-cadence reviewers in `runPills`. Update the picking agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in `docs/guides/herdr.md`.

- A start choice with a pair opens the form on the header. `enter` there submits the run, and the footer names it beside
  `s`.
- The header adds a `Pair:` line with the configured name, source, worker, reviewers, and a suggestion's reason. A
  run-wide edit updates it to `edited`, and a resume has no pair line.
- `runPills` hides reviewers at change cadence and names the final review, matching phase rows. A phase-cadence run still
  shows its reviewers.
- `orchestrate.PairSourceLabel` now exports the source label so the form and choice labels share `last used`.
- Updated the picking agents section of `docs/concepts/orchestrated-runs.md` and the Run button note in
  `docs/guides/herdr.md`.

### Phase 3: Pair warnings

Tasks:

- [x] Add `PairWarnings` with the IQ, tier, same model, same family, high risk without reviewer, missing harness, and missing model rules; draw them under the Review line, list them in `--print`, and print them as `warning:` lines on a run without a terminal. Document the rules in `docs/concepts/orchestrated-runs.md`.

Phase totals: 2 checkpoints, 15m22s, $0.91, 11892316 input / 63851 output / 11548934 cache read / 159739 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `PairWarnings` with the IQ, tier, same model, same family, high risk without reviewer, missing harness, and missing model rules; draw them under the Review line, list them in `--print`, and print them as `warning:` lines on a run without a terminal. Document the rules in `docs/concepts/orchestrated-runs.md`.

- Added `orchestrate.PairWarnings` with the reviewer IQ, reviewer tier, same model, same family, high-risk without a
  reviewer, harness not installed, and model missing from a harness's model list rules. Warnings dedupe by text and
  never block.
- `tui.Catalog.PairWarnings` builds the input from the catalog's candidates and the harnesses discovery probed, so a
  catalog with no quality or discovery data leaves out the rules it cannot judge.
- The start screen draws the warnings in the warning tone beneath the `Review:` line, re-derived on every render.
- `--print` lists them after the pair line, including on a resume, and a run without a terminal prints them before
  starting; both use the same `warning: <text>` lines.
- Documented the rules in `docs/concepts/orchestrated-runs.md` and corrected the design's `PairWarnings` signature.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: main 6042fd7 → 7e30ef5; resolved docs/guides/herdr.md, docs/reference/commands.md; folded 5 checkpoint(s)
- Recipe: ask

## Docs checked

- docs/guides/markdown.md — updated
