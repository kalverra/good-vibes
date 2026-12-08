## Done

- Added `Run.AllFollowUps()`, which merges the run cursor's task and phase follow-ups with the final gate's, using the shared deduplicating append.
- Wired `closeoutPrompt` to `AllFollowUps()` and generalized the close-out prompt's follow-up heading and body to name task, phase, and final reviews.
- Wired `writeSummaryGate` to the same list, so the summary shows task and phase follow-ups when the final gate deferred none and also when the final gate never ran.
- Added summary tests for task/phase-only follow-ups, merged task/phase plus final-gate follow-ups with deduplication, and a run with no final gate.
- Added an end-to-end close-out test where a phase review defers a late finding and the close-out prompt and run summary both name it.
- Updated `GLOSSARY.md` and `docs/concepts/orchestrated-runs.md` to cover late-round narrowing and follow-ups at task, phase, and final-gate scope.

## Deviations

None.

## Open issues

- The summary keeps its follow-up list inside `## Final gate`, so a run with no final gate still heads the list there after "The final gate did not run." A future change could split follow-ups into their own section if that reads poorly.
- `AllFollowUps` does not read unlanded group lanes. A run that stops before landing keeps those findings in lane state, as it did before this change.

## Next-phase notes

None. This is the last task in the change.

## Commit

feat(orchestrate): list task and phase follow-ups

Task and phase reviews can defer late findings, but the close-out and summary still read only the final gate's list. They now share one deduplicated follow-up list so a deferred finding reaches the close-out and run summary even when the final gate deferred none.
