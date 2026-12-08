# Task 3: Config and policy for task and phase late-round narrowing

## Done

- Added `implement.blocking_after` (default `2`) and `implement.late_blocking` (default `["Correctness", "Docs"]`) to `ImplementConfig` and `defaults.toml`, with validation that rejects a negative cutoff and an empty category.
- Saved both settings on `RunSettings` as `BlockingAfter *int` and `LateBlocking []string`; a nil saved value keeps reading config, so older `state.json` files still load.
- Added `BlockingAfter` and `LateBlocking` to `Policy`, filled from saved settings or config, and extracted the shared `splitFindings` rule behind `splitReviewFindings` and `splitFinalFindings`.
- Added config tests for the defaults and rejected values, policy tests for config fallback and saved precedence, and a split test covering the cutoff, late categories, uncategorized findings, and a zero cutoff.
- Regenerated `docs/reference/config.md` and `docs/reference/run-state.md` so the new keys and the earlier review state fields are documented.

## Deviations

- `RunSettings.LateBlocking` uses `json:"late_blocking"` without `omitempty`, matching `FinalLateBlocking` rather than the design's tag. An empty saved list must survive a save; `omitempty` would drop it and a resume would fall back to config.
- Validation lives in `validateReviewSettings`, which also calls `validateFinalSettings`. Adding the checks inline pushed `Config.Validate` over the cyclomatic-complexity limit, and one combined call keeps both review checks in one place.

## Open issues

- `splitReviewFindings` has no caller yet: task and phase reviews still record every finding as blocking and `feedback.md` still lists every finding until the next task wires the callbacks.
- Close-out and summary still read only `Gate.FollowUps` until task and phase follow-ups merge through `Run.AllFollowUps()`.

## Next-phase notes

- Call `Policy.splitReviewFindings(gateFindings(verdicts, nil), cur.Review.Rounds)` in the task and phase review callbacks, keep only blocking findings in `Review.Findings`, and append the rest to `Cursor.FollowUps`.
- Set the new config keys before `startRun` in tests that need a non-default cutoff; `settingsFromConfig` snapshots them at run start, so a later config change does not affect that run.
- These keys are top-level `implement.*` settings, not profile keys. Add profile mirroring only if a later change needs per-profile narrowing.

## Commit

feat(config): add task and phase blocking cutoff

Task and phase reviews need the same late-round narrowing the final gate already has, so a late cosmetic finding no longer keeps a review open. Saving the cutoff beside the run settings keeps a resume on the rule the run started with even after config changes.
