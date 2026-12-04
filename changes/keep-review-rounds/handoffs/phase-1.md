# Phase 1: Phase 1: Number every final review round

## Done

### Task 1: Add `FinalReviews` to the run record, increment and save it at each final review round, and name the verdict, doc re-ask, logs, and diff packet with `r<k>`. Break `runview`'s same-mtime tie on the parsed round, and fix the `laneReview` comment. Docs: update the final gate file names in `docs/concepts/orchestrated-runs.md` and add the `final_reviews` field to `docs/reference/run-state.md`.

- Added `FinalReviews` to the run record. The final gate increments and saves it before each review round, and passes it to `finalReview` instead of the gate's reset-prone `state.Round+1`.
- Named final verdicts, doc re-asks, reviewer logs, and diff packets with `r<k>` (`final-review-r<k>-<n>.md`, `final-review-r<k>-<n>-docs.md`, `final-r<k>`).
- Made `runview` break a same-mtime tie on the parsed final review round, so `r10` beats `r9`, and corrected the `laneReview` name comment.
- Updated `docs/concepts/orchestrated-runs.md` and `docs/reference/run-state.md` with the new names and the `final_reviews` field.
- Updated goldens and added tests for the resume counter, per-round verdict/log files, same-mtime ordering, and a round-2 doc re-ask.

### Task 2: Teach `analyze` the round in final verdict names, so final findings count every round and feed `repeated_next_round`. Docs: say in `docs/guides/analyze-reviews.md` that runs before this change keep only the last final verdict, so their final findings are partial.

- Widened `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$` and set each final finding's round from the first group, so `final-review-r<k>-<n>.md` verdicts now carry `k`.
- Final findings now take part in `countRepeats`, giving `repeated_next_round` final-scope evidence while legacy `final-review-<n>.md` files stay at round 0 and out of the count.
- Added parser, cluster, and build tests covering new and legacy names, a final round-1 finding that repeats in round 2, and coverage counting every round's verdict file.
- Updated `docs/guides/analyze-reviews.md` to say final rounds count toward repeats and that runs from before this change kept only the last final verdict, so their final findings are partial.

## Deviations

None.

## Open issues

### Task 1

- `analyze` still uses `finalFilePattern = ^final-review-(\d+)\.md$`, so new final verdicts are invisible to it until Task 2. Final findings do not count yet.
- Legacy runs have no `final_reviews` and start at 0; their earlier verdicts keep the old `final-review-<n>.md` name and still load.

### Task 2

- `go run ./cmd/good-vibes docs lint` still reports a pre-existing `summary-short` warning in `docs/decisions/release/build-version.md`; it is unrelated to this task.

## Next-phase notes

### Task 1

- Task 2 widens `finalFilePattern` to `^final-review-(?:r(\d+)-)?(\d+)\.md$`, sets `reviewMeta.round` from the first group, and documents that runs from before this change kept only their last final verdict.

### Task 2

- No later task follows in this phase. The change is ready for closeout.
- Legacy runs keep the old final verdict name and remain readable, but their final repeats cannot be recovered.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/changes/unfilled-change-files.md`
- `docs/guides/analyze-reviews.md`
- `docs/reference/run-state.md`
- `internal/analyze/analyze_test.go`
- `internal/analyze/cluster_test.go`
- `internal/analyze/finding.go`
- `internal/analyze/finding_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/state_test.go`
- `internal/orchestrate/testdata/round_trace/final_gate_verify_fix_review_approve.json`
- `internal/orchestrate/testdata/round_trace/parallel_group_verify_fail.json`
- `internal/runview/review.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 500ms, lint 3.3s, markdown 100ms, test 26.9s, tidy 0s, docs 200ms; skipped: test-runs (no matching files), mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
