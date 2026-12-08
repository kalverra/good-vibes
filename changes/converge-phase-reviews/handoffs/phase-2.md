# Phase 2: Phase 2: Narrow late task and phase findings into follow-ups

## Done

### Task 3: Add `implement.blocking_after` (default `2`) and `implement.late_blocking` (default…

- Added `implement.blocking_after` (default `2`) and `implement.late_blocking` (default `["Correctness", "Docs"]`) to `ImplementConfig` and `defaults.toml`, with validation that rejects a negative cutoff and an empty category.
- Saved both settings on `RunSettings` as `BlockingAfter *int` and `LateBlocking []string`; a nil saved value keeps reading config, so older `state.json` files still load.
- Added `BlockingAfter` and `LateBlocking` to `Policy`, filled from saved settings or config, and extracted the shared `splitFindings` rule behind `splitReviewFindings` and `splitFinalFindings`.
- Added config tests for the defaults and rejected values, policy tests for config fallback and saved precedence, and a split test covering the cutoff, late categories, uncategorized findings, and a zero cutoff.
- Regenerated `docs/reference/config.md` and `docs/reference/run-state.md` so the new keys and the earlier review state fields are documented.

### Task 4: Apply `Policy.splitReviewFindings` using cumulative `Cursor.Review.Rounds` in task and…

- Added `Policy.splitReviewVerdicts`, which applies the shared `blocksFinding` rule to a task or phase review round and returns copies keeping only the blocking issues plus the deferred findings.
- Task and phase review callbacks now call `splitReviewOutcome`: it stores only blocking findings on `Cursor.Review.Findings`, appends deferred findings to `Cursor.FollowUps`, and returns only the blocking verdicts so `feedback.md` sends the worker after what still blocks.
- A reviewer whose every finding was deferred now reads as approved, so `tickApprovedReviews` ticks its `## Reviews` box on a deferred phase approval.
- Moved the deduplicating follow-up append into one `appendFollowUps` helper used by `GateState.deferFindings`, the lane, and `landLane`, so a landed parallel lane merges its `FollowUps` into `Run.FollowUps`.
- Added four run tests: late phase deferral with a ticked box, late correctness and uncategorized findings blocking while Tests defers out of feedback, deferral after a `max_rounds` stop and resume using cumulative `Review.Rounds`, and two parallel lanes merging their follow-ups on land.

### Task 5: Add `Run.AllFollowUps()` in `internal/orchestrate/state.go`, wire it into…

- Added `Run.AllFollowUps()`, which merges the run cursor's task and phase follow-ups with the final gate's, using the shared deduplicating append.
- Wired `closeoutPrompt` to `AllFollowUps()` and generalized the close-out prompt's follow-up heading and body to name task, phase, and final reviews.
- Wired `writeSummaryGate` to the same list, so the summary shows task and phase follow-ups when the final gate deferred none and also when the final gate never ran.
- Added summary tests for task/phase-only follow-ups, merged task/phase plus final-gate follow-ups with deduplication, and a run with no final gate.
- Added an end-to-end close-out test where a phase review defers a late finding and the close-out prompt and run summary both name it.
- Updated `GLOSSARY.md` and `docs/concepts/orchestrated-runs.md` to cover late-round narrowing and follow-ups at task, phase, and final-gate scope.

## Deviations

### Task 3

- `RunSettings.LateBlocking` uses `json:"late_blocking"` without `omitempty`, matching `FinalLateBlocking` rather than the design's tag. An empty saved list must survive a save; `omitempty` would drop it and a resume would fall back to config.
- Validation lives in `validateReviewSettings`, which also calls `validateFinalSettings`. Adding the checks inline pushed `Config.Validate` over the cyclomatic-complexity limit, and one combined call keeps both review checks in one place.

### Task 4

- The verdict filter lives in `Policy.splitReviewVerdicts` rather than filtering `reviewOutcome.verdicts` after the fact. One pass over the verdicts splits blocking from deferred, so the saved findings, the approval decision, and `feedback.md` can never disagree about a category.
- Phase review approval relies on the existing `saveStep(StepHandoff)` after `reviewPhase` to persist the cleared `Review` and the new follow-ups. Adding a save inside the approval callback would emit an extra state event, the same reason `recordReview` leaves saving to the round loop.

## Open issues

### Task 3

- `splitReviewFindings` has no caller yet: task and phase reviews still record every finding as blocking and `feedback.md` still lists every finding until the next task wires the callbacks.
- Close-out and summary still read only `Gate.FollowUps` until task and phase follow-ups merge through `Run.AllFollowUps()`.

### Task 4

- Close-out and summary still read only `Gate.FollowUps`; task and phase follow-ups sit on `Run.FollowUps` after landing or a sequential approval but are not rendered until task 5 wires `Run.AllFollowUps()`.
- A review that runs no verdicts (no diff, or every reviewer blocked) skips the split, matching the existing behavior where an empty verdict list approves. A later phase should decide whether that should instead keep the review open.

### Task 5

- The summary keeps its follow-up list inside `## Final gate`, so a run with no final gate still heads the list there after "The final gate did not run." A future change could split follow-ups into their own section if that reads poorly.
- `AllFollowUps` does not read unlanded group lanes. A run that stops before landing keeps those findings in lane state, as it did before this change.

## Next-phase notes

### Task 3

- Call `Policy.splitReviewFindings(gateFindings(verdicts, nil), cur.Review.Rounds)` in the task and phase review callbacks, keep only blocking findings in `Review.Findings`, and append the rest to `Cursor.FollowUps`.
- Set the new config keys before `startRun` in tests that need a non-default cutoff; `settingsFromConfig` snapshots them at run start, so a later config change does not affect that run.
- These keys are top-level `implement.*` settings, not profile keys. Add profile mirroring only if a later change needs per-profile narrowing.

### Task 4

- Add `Run.AllFollowUps()` that combines `r.FollowUps` and `r.Gate.FollowUps` with the shared dedupe rule, then use it in `closeout.go` and `summary.go`.
- `Cursor.FollowUps` is already cloned by `cloneLaneState` and survives `beginPhase`, so the only remaining path is rendering it.
- `appendFollowUps` is unexported in `internal/orchestrate`; `AllFollowUps` can reuse it directly.

### Task 5

None. This is the last task in the change.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `docs/reference/run-state.md`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/final_blocking_test.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/lane_blocking_test.go`
- `internal/orchestrate/policy.go`
- `internal/orchestrate/policy_internal_test.go`
- `internal/orchestrate/policy_test.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/state.go`
- `internal/orchestrate/summary.go`
- `internal/orchestrate/summary_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: gv-fix 300ms, lint 6.7s, markdown 0s, test 1m1.8s, test-runs 1m30.8s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 3; verify failures: 0
