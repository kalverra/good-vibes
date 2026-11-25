# Task 1 notes

## Done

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

## Deviations

- The design only names a profile-level `pair`. Config also accepts `implement.pair`, because a profile overlays its
  keys onto `implement.*`; the profile sets `implement.pair` through that overlay. Validation covers both.
- The final gate still inherits reviewers only from change-cadence phases, as today. `ReviewersFrom = "pair"` records
  the source when the pair supplied that fallback.

## Open issues

- Phase 2 must read the profile pair from the merged config (`implement.pair`) and the pair on the start choice when it
  adds `ResolvePair`; nothing else in this task resolves a pair outside `rating_pairs`.
- The start choice still uses the `by rating` label until Phase 2 replaces it with pair choices.

## Next-phase notes

- `orchestrate.PairFromConfig` and the `Pair` type are in `internal/orchestrate/pair.go` and are ready for
  `ResolvePair`.
- The `pair` field on `StartChoice` is unexported and marks a choice whose final reviewers come from the pair. Draft
  edits treat `FinalReviewersFromPair` like `FinalReviewersFromRun` so the final gate follows a run-wide reviewer edit.
- Tests cover pair config loading and layer merges, profile pair overlay, removed-key messages, pair roster composition,
  pair final inheritance, and a run-wide edit moving the final reviewers.

## Commit

Start runs from named worker and reviewer pairs

Replace the per-level rating worker and reviewer settings with named pairs that a rating selects, so a change gets one
worker and reviewer lineup for the whole run. The final gate records pair provenance and follows run-wide reviewer
edits.
