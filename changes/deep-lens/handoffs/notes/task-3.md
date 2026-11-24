# Task 3 notes

## Done

- Added `Set.ReviewGuidance`, which builds the `### Lens:` blocks for review-stage lenses in name order and joins them with blank lines.
- `loadReviewPrompts` now joins `review_context` and `ReviewGuidance` the way the old helper did, skipping empty parts.
- `reviewContextError` tests `ReviewGuidance() == ""` instead of counting review lenses.
- Deleted `appendLensGuidance`; `lens.For` is now unexported as `forStage` since nothing outside `lens` calls it.
- Added lens tests for zero, one, and two review lenses, including that proposal- and design-only lenses stay out.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Reviewer `.Context` is byte-identical to the old output. `orchestrate` prompt tests pass unchanged, including the override-without-`.Context` errors and the design-only lens case.
- `Set.All()` remains exported for callers such as review-analysis that need the raw lenses.

## Commit

Move review lens guidance into lens.Set

The `### Lens:` block format belongs with the review-stage lenses that define it, not in orchestrate. Keeping it in one method lets `reviewContextError` ask the same source whether any review guidance applies.
