# Phase 2 fix note

## Done

- `loadReviewPrompts` builds the `promptSet` first and calls `checkRules` once at the end, so the `.Rules` guard lives in one place.
- The three per-template `.Rules` booleans became one `ruleChecks` slice holding each label with its check, so adding a reviewer template means one entry, not three edits.
- `TestReviewStackReloadsWhenTheBaseMoves` builds its first commit with `promptReviewRepo` and its second with `turnGit`, dropping the local git closure.
- The earlier fix round still holds: the guard re-runs after a base sync, `writeDiffPacket` writes only the diff, and the lane cache holds reloads only.

## Deviations

None.

## Open issues

- None.

## Next-phase notes

- `good-vibes standards` can read `review.Load` directly; the lane cache is only for a base that moved after prompt load.
- A new configurable reviewer prompt template needs a label and `.Rules` check in `loadReviewPrompts`'s `ruleChecks` slice, plus its compile field.

## Commit

refactor(review): check rules guard in one place

The `.Rules` guard was written three times and repeated its labels in `checkRules`, so a new reviewer template needed matching edits in every copy. One list built with the prompt set keeps the guard and its labels together.
