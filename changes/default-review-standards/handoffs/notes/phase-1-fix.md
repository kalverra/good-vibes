# Phase 1 fix: Ship the built-in standards and extend the stack

## Done

- `review` now owns both reserved entries, `review.Default` and `review.Inherit`. `config` imports them instead of
  defining a second set, and the unknown-`@` rule has one owner.
- `resolveReviewContext` calls `validateReviewContextEntries` once up front and then only splices. Its seven parameters
  became four, with the inherited list and its origins passed as one `inheritedList` value.
- One `inheritable` if drives both the plain list and profile lists, with the profile's error naming
  `profile: <name>` rather than the file that defined it. Using a plain `if` instead of a single-case switch also
  clears the `gocritic` lint finding.
- Renamed the local `merged` variable in `config.Load` to `result`, so it no longer shadows the `merged` type.
- Added table cases through `config.Load` for a profile's unknown entry, a profile's repeated entry, a profile
  `@inherit` that repeats a plain-list entry, and a repeated `@inherit`. Removed the duplicate missing-file assertion.

## Deviations

None.

## Open issues

- `config` imports `review`, so `review` must not import `config`. Phase 2 extends `review.Load` with a repo and base
  revision; keep that dependency direction.
- A profile's invalid list is reported with the profile layer, while the plain list reports the file that set it. Both
  messages still name the key and the entry.

## Next-phase notes

- Use `review.Default` and `review.Inherit` for the reserved entries; the old `config.ReviewContextDefault` and
  `config.ReviewContextInherit` constants are gone.
- `inheritedReviewContext` and `reviewContextOrigin` are internal merge helpers. Phase 2's `review.Load` keeps its own
  origin handling for resolved sources.

## Commit

refactor(config): share review context rules

The reserved token and the entry checks lived in two packages, so a change to
one could drift from the other. Keeping both in `review` gives the merge and the
loader one definition, and the smaller merge helpers make the splice path easier
to follow.
