## Done

- Added `change.Level`, `change.Ratings`, `ParseLevel`, `Badge`, `Rank`, `MaxLevel`, and `parseRatingLine` in `internal/change/rating.go` with unit tests in `internal/change/rating_test.go`.
- Added `Meta.Complexity` and `Meta.Risk` to `internal/change/proposal.go` (decoded and normalized via `ParseLevel`), keeping `Meta.Effort` intact for the staged cutover.
- Added per-phase `Complexity:`/`Risk:` parsing, `Todo.DesignRatingLines`, `Phase.Ratings()`, `Todo.MaxRatings()`, and `EffectiveRatings()` in `internal/change/todo.go` with unit tests in `internal/change/todo_test.go`.
- Added `"complexity is"`, `"risk is"`, and `"complexity and risk"` prefixes to `isDecisionMetaParagraph` in `internal/change/prbody.go` with a unit test in `internal/change/prbody_test.go`.
- Added proposal/phase `complexity` and `risk` validation and design-level rating rejection in `internal/check/check.go` with unit tests in `internal/check/check_test.go`.

## Deviations

None.

## Open issues

- Legacy `Effort` types, fields, and `check` rules remain in place until Phase 5 so existing downstream packages continue to compile and pass tests.

## Next-phase notes

- Phase 1 task 2 (`internal/config` schema and validation) can proceed directly; `change.Level` values (`low`, `medium`, `high`) must be mirrored in `internal/config` validation as planned.

## Commit

Add complexity and risk domain types and check rules

Introduce orthogonal complexity and risk rating types, per-phase TODO parsing, PR body meta-paragraph filtering, and validation rules in `internal/change` and `internal/check`. Keeping legacy `effort` intact during this phase allows downstream packages to migrate incrementally without breaking the build.
