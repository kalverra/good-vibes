# Phase 1 fix: Ship the built-in standards and extend the stack

## Done

- `validateReviewContextEntries` no longer takes `allowInherit`. Every caller passed `true`, so the clause only hid
  the rule; the function now always accepts `review.Inherit`, and its comment says the plain list expands the token
  while a profile list keeps it until the overlay.
- `merge` no longer tests the key twice. A new `mergeReviewContext` helper takes the merged result, the source, the key,
  and the value, dispatches on the plain versus profile key itself, and returns the value to store. The key loop is one
  call, and `inheritable` is gone.
- The profile list's validation and per-entry origins moved into that helper, so the two paths sit side by side instead
  of in a nested `else if`.

## Deviations

None.

## Open issues

- `mergeReviewContext` mutates `result.listOrigins` for the key it handles and returns the value; `merge` still owns
  `values` and `origins`. Keep that split if a later list becomes inheritable.
- `config` still imports `review` for the reserved entries. `review` must not import `config`.

## Next-phase notes

- Use `review.Default` and `review.Inherit` for reserved entries.
- Phase 2's `review.Load` keeps its own origin handling for resolved sources; the merge helpers stay internal.

## Commit

refactor(config): simplify review context merge

The `allowInherit` flag never varied and the key was tested twice, so the merge
path read as two rules where there is one. One helper that dispatches on the key
keeps the plain and profile cases together and makes the next list change a
single edit.
