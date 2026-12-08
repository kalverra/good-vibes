---
slug: converge-phase-reviews
run: 20261208-005113-converge-phase-reviews
outcome: done
generated: 2026-12-08T01:39:20Z
---

# Run summary: converge-phase-reviews

## Outcome

- Status: done
- Branch: converge-phase-reviews
- Close-out: written
- Close: pending
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)
- Final verdict: docs:claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 2
- Checkpoints: 6
- Duration: 43m15s
- Cost: $1.93
- Fresh input tokens: 984378
- Cache read tokens: 47523789
- Cache write tokens: 186607
- Output tokens: 193001

| Model | Tokens | Cost |
| --- | ---: | ---: |
| claude-sonnet-5-5 | 2772083 | $1.16 |
| fireworks-ai/accounts/fireworks/models/deepseek-v4p1-flash-1017 | 46115692 | $0.78 |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker model | 21m5s | 49% |
| Worker commands | 10m32s | 24% |
| Worker other | 1m40s | 4% |
| Gate checks | 7m18s | 17% |
| Review | 1m30s | 3% |
| Other | 1m10s | 3% |

Slowest commands:

| Command | Kind | Count | Time |
| --- | --- | ---: | ---: |
| `go test ./internal/orchestrate/ ./internal/cli/ -count=1` | test | 4 | 4m5s |
| `good-vibes verify test-runs` | other | 1 | 1m27s |
| `go test ./internal/orchestrate -count=1` | test | 1 | 55s |
| `good-vibes verify test` | other | 1 | 22s |
| `go test -short ./... -count=1` | test | 1 | 19s |

Duplicate work:

- `go run ./cmd/good-vibes docs lint`: 7 runs, 7s; the gate ran `docs` 3 times, 1s.
- `go run ./cmd/good-vibes docs generate --check`: 1 run, 5s; the gate ran `docs-generated` 2 times, 9s.
## Phases

### Phase 1: Persist per-scope review state and wire follow-up rounds

Tasks:

- [x] Add `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `FollowUps` to `Cursor` in `internal/orchestrate/state.go`, preserve `Cursor.Review` across resume when `Round` resets and Herdr sessions clear, clear it on task approval, phase-review approval, and `beginPhase`, clone it in `internal/orchestrate/group.go`, and generalize `finalFollowUp` into `reviewFollowUp` in `internal/orchestrate/prompt.go` with unit tests for state persistence and reset.
- [x] Build `-fix` follow-up diff packets from `Cursor.Review.Reviewed` in `internal/orchestrate/lane.go`, pass `FollowUp` into `reviewerPrompt`, add `## Follow-up round` to `internal/orchestrate/prompts/reviewer.md` after `## Verify`, record `Rounds`, `Reviewed`, `Findings`, and `Verdicts` after each task and phase review, update `docs/concepts/orchestrated-runs.md` for task and phase follow-up rounds across resumes, and add lane and run tests covering round-2 follow-up prompts, cleared-session resumes, and clean round-1 resets on the next task.

Phase totals: 2 checkpoints, 17m3s, $0.35, 23995425 input / 73642 output / 23610328 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `FollowUps` to…

- Added `ReviewState` (`Rounds`, `Reviewed`, `Findings`, `Verdicts`) and `Cursor.Review` plus `Cursor.FollowUps` in `internal/orchestrate/state.go`, with a clone method for saved lane snapshots.
- Cleared `Cursor.Review` on task approval, on phase-review approval, and in `beginPhase`; `Cursor.FollowUps` stays for the whole lane.
- Cloned `Review` and `FollowUps` in `cloneLaneState`, so a group lane snapshot never shares those slices with the live lane.
- Generalized `finalFollowUp` into `reviewFollowUp` and added a `FollowUp` field to `reviewerPrompt`; the final gate's behavior is unchanged.
- Added state round-trip, resume/ClearHerdrSessions, group-clone, `beginPhase`, and task-approval reset tests.

### Task 2: Build `-fix` follow-up diff packets from `Cursor.Review.Reviewed` in…

- Every task and phase review round now records `Rounds`, the judged `Reviewed` tree, blocked `Findings`, and `Verdicts` on `Cursor.Review`; task approval, phase-review approval, and `beginPhase` clear it.
- `reviewFollowUpContext` builds a `<stem>-fix` packet from the prior reviewed tree, and `reviewerPrompt` receives the shared `reviewFollowUp` struct.
- `prompts/reviewer.md` renders `## Follow-up round` after `## Verify`, naming the prior verdict files and findings and asking the reviewer to confirm each fix against the fix-only diff.
- `docs/concepts/orchestrated-runs.md` documents task and phase follow-up rounds across resumes.
- New run tests cover task and phase round-2 prompts, fix-only packets, a cleared-reviewer-session resume that continues `Rounds`, and a clean round-1 reset on the next task.

### Phase 2: Narrow late task and phase findings into follow-ups

Tasks:

- [x] Add `implement.blocking_after` (default `2`) and `implement.late_blocking` (default `["Correctness", "Docs"]`) to `internal/config/config.go` and `internal/config/defaults.toml` with validation, save them on `RunSettings` in `internal/orchestrate/state.go`, and wire `Policy.splitReviewFindings` alongside `Policy.splitFinalFindings` via a shared `splitFindings` helper in `internal/orchestrate/policy.go` with config and policy tests.
- [x] Apply `Policy.splitReviewFindings` using cumulative `Cursor.Review.Rounds` in task and phase reviews in `internal/orchestrate/lane.go`: move deferred findings to `Cursor.FollowUps`, filter `feedback.md` to blocking findings only, tick `## Reviews` boxes for phase reviewers with zero blocking findings on deferred approval, and merge lane `FollowUps` into `Run.FollowUps` when parallel groups land in `internal/orchestrate/group.go`, with tests for late deferral, blocking correctness/uncategorized findings, resume across `max_rounds`, and parallel lane merging.
- [x] Add `Run.AllFollowUps()` in `internal/orchestrate/state.go`, wire it into `internal/orchestrate/closeout.go` and `internal/orchestrate/summary.go` so task and phase follow-ups appear in close-out and run summaries alongside final-gate follow-ups, update `GLOSSARY.md` (`## Follow-up`) and `docs/concepts/orchestrated-runs.md` to cover task and phase late-round narrowing and follow-ups, and add close-out and summary tests.

Phase totals: 4 checkpoints, 25m24s, $1.57, 24217492 input / 115001 output / 23464015 cache read / 186607 cache write tokens

Checkpoints: task-3, task-4, task-5, final Review fixes: 0 Integration checks: 0

#### Done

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

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask

## Docs checked

- docs/concepts/configuration.md — still true: it covers the config layers, their order, env naming, and profile overlay. The diff adds two plain `implement.*` keys (`blocking_after`, `late_blocking`) with defaults and validation; they use the same merge path, so no layer or override rule changed. The key list and defaults live in `docs/reference/config.md`, which the diff already updated. (docs:claude@claude-sonnet-5-5)
