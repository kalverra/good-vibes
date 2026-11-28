# Task 5 note

## Done

- Added `Resolve func(Role) string` to `PairInput` and `StartInput`, and passed it from `PlanStart`.
- Wired both `cli` start paths to `catalog.ModelFor`, so history resolves a tier to its exact model.
- Grouped used lineups by a resolved key (`opencode:mid` and `opencode@deepseek` share one count), while the offered
  record keeps the newest run's spelling.
- Made `pairAvailable` check a tier role's resolved model against a non-empty model list.
- Added tests for spelling grouping through `usedPairs` and `StartInput`, and for a resolved tier model that is listed,
  absent, uncheckable on an empty list, and uncheckable with a nil `Resolve`.

## Deviations

None.

## Open issues

- A role `Resolve` cannot place (an unknown tier) keeps its saved spelling in the group key, so it does not merge with
  the harness default. The design did not say how to treat an unresolved role; this is the conservative choice.

## Next-phase notes

- The docs task still owns the note in `docs/concepts/orchestrated-runs.md` that a used lineup is offered only while its
  harness and exact model are available.
- `ResolvePairs`' `add` dedupe still compares roles as saved, so a config pair spelled as a tier and a used lineup
  spelled as the same exact model can appear as two choices. The design scopes `Resolve` to the history group key and
  availability check only.

## Commit

Resolve tier spellings when counting used lineups

A run saved as `opencode:mid` and one saved as the exact model it names counted as two lineups, so a habit split its
count and a tier's missing model went unchecked. Reading the model through the catalog's lookup makes both spellings
share one count and checks the model a tier names against what discovery found.
