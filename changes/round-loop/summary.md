---
slug: round-loop
run: 20261119-175542-round-loop
outcome: done
generated: 2026-11-19T18:34:46Z
---

# Run summary: round-loop

## Outcome

- Status: done
- Branch: round-loop
- Close-out: written
- Final verdict: agy@gemini-4-neon-high approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 4
- Checkpoints: 5
- Duration: 30m56s
- Cost: $—
- Fresh input tokens: 1550554
- Cache read tokens: 26608184
- Cache write tokens: 0
- Output tokens: 236369

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-hydrogen-medium | 28395107 | $— |

## Phases

### Phase 1: The round loop runs tasks

Tasks:

- [x] Record the round trace golden from today's code for the four scenarios, then add `round.go` with `runRounds`, `roundSpec`, `localStage`, `fileFeedback`, and `l.active` (read first by `budgets` and `maxVerifyFails`), and move `lane.task` onto it. Add `round_test.go` table tests for stops, entry stages, saves, and the sink calls. The golden and every existing run test pass unchanged. Add "Round loop" to `GLOSSARY.md`.

Phase totals: 1 checkpoints, 11m12s, $—, 4900991 input / 41425 output / 4646559 cache read / 0 cache write tokens

Checkpoints: task-1 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Record the round trace golden from today's code for the four scenarios, then add `round.go` with `runRounds`, `roundSpec`, `localStage`, `fileFeedback`, and `l.active` (read first by `budgets` and `maxVerifyFails`), and move `lane.task` onto it. Add `round_test.go` table tests for stops, entry stages, saves, and the sink calls. The golden and every existing run test pass unchanged. Add "Round loop" to `GLOSSARY.md`.

- Recorded the four-scenario round trace golden in `internal/orchestrate/round_trace_test.go` and `internal/orchestrate/testdata/round_trace/*.json` before moving any loop.
- Added `internal/orchestrate/round.go` with `runRounds`, `roundSpec`, `stageStore`/`localStage`, and `feedbackSink`/`fileFeedback`.
- Added `l.active` on `lane` in `internal/orchestrate/lane.go`, read first by `l.budgets()` and `l.maxVerifyFails()`, and moved `lane.task` onto `runRounds`.
- Added table tests in `internal/orchestrate/round_test.go` covering stops, entry stages, saves, sink calls, and `l.active` cleanup.
- Added "Round loop" to `GLOSSARY.md`.

### Phase 2: Phase reviews run on the loop

Tasks:

- [x] Move `reviewPhase` and `phaseFixTurn` onto `runRounds`: entry at review or at work from `Cursor.PhaseReview`, the `passed` hook for the phase fix checkpoint, and feedback removal through the sink. Add table tests for review-first entry and the `PhaseReview` mapping. The golden and the phase review tests pass unchanged.

Phase totals: 1 checkpoints, 5m28s, $—, 4900991 input / 41425 output / 4646559 cache read / 0 cache write tokens

Checkpoints: task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 2: Move `reviewPhase` and `phaseFixTurn` onto `runRounds`: entry at review or at work from `Cursor.PhaseReview`, the `passed` hook for the phase fix checkpoint, and feedback removal through the sink. Add table tests for review-first entry and the `PhaseReview` mapping. The golden and the phase review tests pass unchanged.

- Moved `reviewPhase` and `phaseFixTurn` onto `runRounds` in [lane.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/lane.go), entering at `stageReview` or `stageWork` based on `Cursor.PhaseReview`, running `ensurePhaseFixNote` and `checkpointPhaseFix` in `passed`, and removing the feedback file through `fileFeedback.approved()`.
- Added `persist bool` to `localStage` and optional `label string` to `fileFeedback` in [round.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/round.go).
- Added `TestRunRoundsReviewFirstEntry` and `TestPhaseReviewStageMapping` in [round_test.go](file:///Users/adamhamrick/Projects/good-vibes/.good-vibes/worktrees/round-loop/internal/orchestrate/round_test.go).

### Phase 3: Integration runs on the loop

Tasks:

- [x] Give `runVerify` a log-name parameter and delete `l.verifyName`. Move `integrateGroup` onto `runRounds` with `GroupState` counters, the `begin` hook that mirrors the round into the run record, and `clearTask` on failure paths. Delete the integration's `l.budget` set and reset. The golden and the parallel group tests pass unchanged.

Phase totals: 1 checkpoints, 4m22s, $—, 4900991 input / 41425 output / 4646559 cache read / 0 cache write tokens

Checkpoints: task-3 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Give `runVerify` a log-name parameter and delete `l.verifyName`. Move `integrateGroup` onto `runRounds` with `GroupState` counters, the `begin` hook that mirrors the round into the run record, and `clearTask` on failure paths. Delete the integration's `l.budget` set and reset. The golden and the parallel group tests pass unchanged.

- Gave `runVerify` and `verifyAttempt` a `logName` parameter, updated all callers (`task`, `reviewPhase`, `integrateCombinedTree`, and `integrateGroup`), and deleted `l.verifyName`.
- Moved `integrateGroup` onto `runRounds` using `GroupState.Round` and `GroupState.Budgets`, the `begin` hook mirroring `Group.Round` into `run.Round` and saving, and `clearTaskFeedback` (plus error-path `clearTask` calls) for failure paths.
- Deleted `integrateGroup`'s `l.budget` set and reset; `l.budgets()` now reads `&r.run.Group.Budgets` from `l.active`.
- Verified `golangci-lint run ./internal/orchestrate/...` (0 issues) and `go test ./internal/orchestrate/...` (including round trace golden and parallel group tests) pass.

### Phase 4: The final gate runs on the loop

Tasks:

- [x] Add `gateStage` and `gateFeedback`, and move `finalGate` and its three step funcs onto `runRounds` with the final verify config, `final.verify.max_fails`, and `highLevelIssues` in the review outcome. Delete `l.budget` and `l.failsLimit`. Add table tests for entry at each saved gate stage and for the gate sink clearing after the fix turn. The golden and the final gate tests pass unchanged. Docs: in `docs/concepts/orchestrated-runs.md` "The loop", say that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

Phase totals: 2 checkpoints, 9m3s, $—, 9801982 input / 82850 output / 9293118 cache read / 0 cache write tokens

Checkpoints: task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 4: Add `gateStage` and `gateFeedback`, and move `finalGate` and its three step funcs onto `runRounds` with the final verify config, `final.verify.max_fails`, and `highLevelIssues` in the review outcome. Delete `l.budget` and `l.failsLimit`. Add table tests for entry at each saved gate stage and for the gate sink clearing after the fix turn. The golden and the final gate tests pass unchanged. Docs: in `docs/concepts/orchestrated-runs.md` "The loop", say that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

- Added `gateStage` and `gateFeedback` in `internal/orchestrate/round.go`.
- Moved `finalGate` and its three step functions (`finalVerifyStep`, `finalFixStep`, `finalReviewStep`, and `finishFinalReview`) in `internal/orchestrate/final.go` onto `runRounds`, using `final.verify`, `final.verify.max_fails`, and `highLevelIssues` in the review outcome.
- Deleted `l.budget` and `l.failsLimit` from `lane` in `internal/orchestrate/lane.go`.
- Added table tests `TestGateStageEntry` and `TestGateFeedbackClearsAfterFixTurn` in `internal/orchestrate/round_test.go`.
- Updated `docs/concepts/orchestrated-runs.md` under "The loop" to state that tasks, phase reviews, integration rounds, and the final gate share one round loop with the same budget rules.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
