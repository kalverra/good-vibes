# Task 1: Number every final review round

## Done

- Added `FinalReviews` to the run record. The final gate increments and saves it before each review round, and passes it to `finalReview` instead of the gate's reset-prone `state.Round+1`.
- Named final verdicts, doc re-asks, reviewer logs, and diff packets with `r<k>` (`final-review-r<k>-<n>.md`, `final-review-r<k>-<n>-docs.md`, `final-r<k>`).
- Made `runview` break a same-mtime tie on the parsed final review round, so `r10` beats `r9`, and corrected the `laneReview` name comment.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/run-state.md` with the new names and the `final_reviews` field.
- Updated goldens and added tests for the resume counter, per-round verdict/log files, same-mtime ordering, and a round-2 doc re-ask.

## Deviations

None.

## Open issues

- `analyze` still uses `finalFilePattern = ^final-review-(\d+)\.md$`, so new final verdicts are invisible to it until Task 2. Final findings do not count yet.
- Legacy runs have no `final_reviews` and start at 0; their earlier verdicts keep the old `final-review-<n>.md` name and still load.

## Next-phase notes

- Task 2 widens `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$`, sets `reviewMeta.round` from the first group, and documents that runs from before this change kept only their last final verdict.

## Commit

feat(orchestrate): keep every final review round

The gate reused one verdict name every round, so each review overwrote the last and a resumed gate could reuse an earlier packet's number. A run-wide counter now numbers every final artifact so earlier rounds stay on disk for analysis and views.
