# Phase 1: Phase 1: Add complexity and risk parsing, config schema, and check rules

## Done

### Task 1: Add `change.Level`, `change.Ratings`, `Meta.Complexity`/`Meta.Risk`, per-phase `Complexity:`/`Risk:` parsing (plus `Todo.DesignRatingLines`, `MaxRatings`, `EffectiveRatings`), `prbody` meta-paragraph prefixes, and `check` validation rules with unit tests in `internal/change` and `internal/check`.

- Added `change.Level`, `change.Ratings`, `ParseLevel`, `Badge`, `Rank`, `MaxLevel`, and `parseRatingLine` in `internal/change/rating.go` with unit tests in `internal/change/rating_test.go`.
- Added `Meta.Complexity` and `Meta.Risk` to `internal/change/proposal.go` (decoded and normalized via `ParseLevel`), keeping `Meta.Effort` intact for the staged cutover.
- Added per-phase `Complexity:`/`Risk:` parsing, `Todo.DesignRatingLines`, `Phase.Ratings()`, `Todo.MaxRatings()`, and `EffectiveRatings()` in `internal/change/todo.go` with unit tests in `internal/change/todo_test.go`.
- Added `"complexity is"`, `"risk is"`, and `"complexity and risk"` prefixes to `isDecisionMetaParagraph` in `internal/change/prbody.go` with a unit test in `internal/change/prbody_test.go`.
- Added proposal/phase `complexity` and `risk` validation and design-level rating rejection in `internal/check/check.go` with unit tests in `internal/check/check_test.go`.

### Task 2: Add `implement.complexity` (`worker`, `max_rounds`) and `implement.risk` (`reviewers`, `review_cadence`, `final`) tables, validation, and `# docgen:keys` entries in `internal/config`, with tests verifying layering and omitted vs explicit empty `reviewers = []`.

- Added `ComplexityConfig` (`worker`, `max_rounds`) and `RiskConfig` (`reviewers`, `review_cadence`, `final`) plus `ImplementConfig.Complexity` and `ImplementConfig.Risk` maps in `internal/config/config.go`.
- Added `validateComplexity`, `validateRisk`, `validateRatingLevel`, and shared `FinalConfig.validate` in `internal/config/config.go`, keeping `ImplementConfig.Effort` intact for the staged cutover.
- Added commented `[implement.complexity.*]` / `[implement.risk.*]` examples and `# docgen:keys` rows (`implement.complexity.<level>.*`, `implement.risk.<level>.*`) in `internal/config/defaults.toml`.
- Added unit tests in `internal/config/config_test.go` verifying schema keys, loading, validation errors, omitted (`nil`) vs explicit empty (`reviewers = []`) slices, and multi-layer config merging.

## Deviations

None.

## Open issues

### Task 1

- Legacy `Effort` types, fields, and `check` rules remain in place until Phase 5 so existing downstream packages continue to compile and pass tests.

### Task 2

- `docs/reference/config.md` is not regenerated yet; `docs generate` and legacy `implement.effort` removal happen in Phase 5.

## Next-phase notes

### Task 1

- Phase 1 task 2 (`internal/config` schema and validation) can proceed directly; `change.Level` values (`low`, `medium`, `high`) must be mirrored in `internal/config` validation as planned.

### Task 2

- Phase 2 (`internal/implement`, `internal/orchestrate`, `internal/cli`) can read `cfg.Implement.Complexity` and `cfg.Implement.Risk` directly; `RiskConfig.Reviewers != nil` distinguishes an explicit `reviewers = []` override from an omitted field.

## Files touched

- `internal/change/prbody.go`
- `internal/change/prbody_test.go`
- `internal/change/proposal.go`
- `internal/change/rating.go`
- `internal/change/rating_test.go`
- `internal/change/todo.go`
- `internal/change/todo_test.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 8.3s, test 1m8.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
