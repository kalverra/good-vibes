## Done

- Added `implement.suggest` with per-risk cadence defaults, a high-complexity one-step raise, and `defer_limit`, plus validation and generated config docs.
- Implemented `SuggestCadence` and applied it below a person's edit, risk entries, and an explicit `review_cadence`, saving `CadenceSource` and `CadenceReason` on every `PhaseLineup`.
- Showed `suggested · <reason>` on the start screen, in `--print`, in `status`, and carried `cadence_source` and `cadence_reason` in the feed.
- Kept the saved source through run-time roster writes, so an agent edit after a resume does not lose it.
- Covered the rule cases, precedence, a resume that keeps the saved source, and the `hold-blocked-turns` ratings yielding `task, task, phase, phase`.
- Added **Suggested cadence** to `GLOSSARY.md` and updated **Review cadence** in `docs/concepts/orchestrated-runs.md`.

## Deviations

- The design signature named `[]implement.PhaseBrief`, which does not exist. `SuggestCadence` takes `[]change.Phase`, and I corrected that line in the design.
- `defer_limit = 0` means no cap, matching the config comment. Only rated phases move; unrated phases stay at `change`, so a project with no ratings is not pushed into phase reviews.
- Config origins now flow through `StartInput` and `StartRequest`. When origins are nil, a non-empty `review_cadence` is treated as explicit; the loaded embedded default still loses to the suggestion.
- The start screen appends the suggestion to the phase's pill line rather than adding another row.

## Open issues

- A suggestion that moves every phase to `task` or `phase` leaves no change-cadence phase, so a final gate with no explicit reviewers or verify turns off. `TestPrepareStart/max_rounds_flag_beats_complexity` now reflects that.
- `status` and the feed show the saved source; they never recompute a suggestion after config changes.

## Next-phase notes

- `cadencePlanFor` and `applyCadenceChoice` in `startplan.go` are the single resolution point; `Draft.initRoster` and `StartChoice.FillRoster` both use them.
- The final worker suggestion and printing the review plan from `good-vibes design` are still the second task in this phase.
- The reason text names the ratings first and appends `N phases would defer to the final gate` only to phases the defer rule moved.

## Commit

feat(implement): suggest review cadence per phase

A new run should review where its risk is without every phase inheriting one global cadence. The suggestion uses the phase ratings, keeps an explicit config or risk entry in charge, and saves its source so the start screen, print, status, and a resume agree.
