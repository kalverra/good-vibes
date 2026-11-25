# Task 1: Phase 1: Order-proof failure fingerprint

## Done

- `Result.Fingerprint` now hashes each failed check's normalized output as trimmed, deduplicated, sorted lines, so output order and repeated lines no longer change the hash.
- `NormalizeOutput` drops `(cached)` markers in addition to durations and `ok pkg 1.2s` timings.
- Added `Budgets.repeatsLast`, and `runRoundVerify` uses it for the "same failure" note instead of `Repeats >= 1`.
- Added the `Failure fingerprint` glossary term and updated `docs/concepts/orchestrated-runs.md` for the repeat stop and the feedback note.
- Added tests for reordered, duplicated, and cached output, for the three-reordered-failures stop, and for the honest repeat note.

## Deviations

None.

## Open issues

None.

## Next-phase notes

The phase guard can rely on `repeatsLast` for fingerprint comparison. `Budgets.Repeats` still counts identical failures for the three-in-a-row stop; only the feedback note changed to compare against the last failure.

## Commit

Make failure fingerprints order-proof

The repeat stop and the "same failure" feedback note claimed a match even
when a tool reordered output, printed fresh durations, or served a cached
line. Sorting, deduplicating, and normalizing the failed lines makes the
fingerprint stable, and `repeatsLast` ties the note to an actual match.
