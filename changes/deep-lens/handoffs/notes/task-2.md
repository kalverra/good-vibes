# Task 2 notes

## Done

- Added `lens.Gap` and `Set.Unfilled(stage, body)`, which reports missing and comment-only sections in name order.
- Moved `stripComments` and the `htmlComment` regex from `check` into `lens`.
- `check.Change` and `check.Changes` now take a `lens.Set`; `lensSectionFindings` only maps gaps to today's two messages.
- Both status gates (proposal while proposed, design while accepted or designed) stay in `check`.
- Lens tests cover missing, comment-only, unclosed-comment, "Not relevant: why", case-insensitive titles, stage filtering, and the empty set; check tests build lenses with `lens.New`.

## Deviations

None.

## Open issues

- `orchestrate` still filters `Set.All()` with `lens.For`; `ReviewGuidance` and the `reviewContextError` change are the next task's work.
- `lens.For` stays exported until `orchestrate` stops calling it.

## Next-phase notes

- `Set.Unfilled` filters through `For`, so it inherits the name order `New` and `Load` establish.
- The zero-value `lens.Set{}` works as an empty set, but the check tests use `lens.New()` to keep the "build a set" habit.

## Commit

Add Set.Unfilled and move the filled rule

Check now asks the lens set which sections are unfilled, so the missing-or-comment-only rule lives with the sections it describes instead of in the checker.
