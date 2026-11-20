# Close-out

## Consequences

- **Easier:** Tuning worker strength and review rigor independently via `implement.complexity` and `implement.risk` without duplicating profile blocks.
- **Easier:** Judging prefilled phase lineups on the TUI start screen, because each phase's `Complexity` and `Risk` reasons now appear directly above its task list.
- **Easier:** Keeping run-wide round budgets and the final gate aligned with the hardest and riskiest phase in a change rather than an under-rated design fallback.
- **Harder:** Breaking cutover — existing configs with `[implement.effort]`, unmigrated proposals with `effort:`, and external consumers expecting `feed` v8 (`effort*` fields) fail until updated to `complexity`/`risk` and `feed` v9.
- **Revisit:** `internal/config` cannot import `internal/change`, so valid rating levels (`low`, `medium`, `high`) are mirrored in both packages. If more packages need the scale, extract `Level` into a small shared leaf package.

## Alternatives considered

- **Named profile indirection or a 3x3 combo matrix:** Rejected because worker choices and review rigor vary independently; six direct axis tables compose every combination without duplicating profiles or inventing merge rules.
- **Design-level `Complexity:`/`Risk:` fallback:** Rejected because silent inheritance hides cheap phases inside hard changes and lets a `medium` design under-review a `high`-risk phase. Explicit per-phase ratings with max-across-phases derivation solve both.
- **Separate Go types for `Complexity` and `Risk`:** Rejected because both axes share the same three-level scale, parsing, badge formatting, and `MaxLevel` ranking. Sharing `change.Level` inside `change.Ratings` avoids duplicate helpers while struct field names keep the axes distinct.
- **Single combined rating line per phase:** Rejected because a low-complexity, high-risk phase needs separate worker and review reasons visible on the start screen.
- **Keeping `effort` as a compatibility alias:** Rejected in favor of a clean break so schemas, config, feed v9, templates, and docs stay simple.

## Implementation notes

- **Plan deviation on `--profile` with `--print` / `--no-pick`:** Dropping full profile preloading on non-interactive paths caused `selectInitialChoice` in `internal/orchestrate` to fall back to `"by rating"` even when `--profile` was passed. `selectInitialChoice` now skips `"by rating"` when `ExplicitProfile` is set and `Profiles` is nil.
- **Cutover ordering:** Removing `change.Effort` and `implement.effort` in the final phase required cleaning up `internal/runview`, legacy `internal/cli` tests, and `docs/reference/config.md` together so compilation and `docgen` checks stayed green.
- **Omitted vs. empty `reviewers = []`:** `implement.risk.<level>.reviewers = []` relies on `go-toml/v2` distinguishing a non-nil empty slice (explicitly verify-only) from `nil` (inherit base reviewers). Future config-merging changes must preserve non-nil empty slices.
- **Herdr UI verification limit:** `internal/herdr/mod/panel.js` has no automated DOM test harness; only JS syntax checks (`TestCheckEmbeddedMod`) and `feed` v9 golden tests run automatically.
- **No built-in model assignments:** `good-vibes` ships the two scales with commented examples only; projects must configure `[implement.complexity.*]` and `[implement.risk.*]` to enable rating-based routing.

## Follow-ups

None.
