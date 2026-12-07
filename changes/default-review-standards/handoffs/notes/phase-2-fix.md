# Phase 2 fix note

## Done

- `loadReviewStack` re-runs the `.Rules` override guard whenever a base sync makes it reload, using flags recorded in `promptSet`.
- `writeDiffPacket` keeps its old signature; `review()` and `finalReview()` select and write the nested rules, so the fix packet no longer gets a stray `rules.md`.
- The lane cache holds only reloads: the seeding sites and `reviewStackSet` are gone, and the stack loaded at start is read from `r.prompts`.
- The override guard test covers reviewer, handoff, and final templates with and without a nested file, and a lane test covers handoff selection plus `.Rules` on a resumed turn.
- `countLines` lost its dead empty-body branch, and the duplicate root-body assertion is gone.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `good-vibes standards` can read `review.Load` directly; the lane cache is only for a base that moved after prompt load.

## Commit

fix(review): re-check rules guard after a base sync

A custom template without `.Rules` could load before a sync and then silently drop a nested `REVIEW.md` that landed on the new base. Re-checking the guard on reload keeps the design's promise that rules are never dropped.
