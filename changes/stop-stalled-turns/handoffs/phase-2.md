# Phase 2: Phase 2: Stop unchanged fix turns

## Done

### Task 2: Export `gate.Snapshot` and `gate.ChangedPaths`. Add `Budgets.NoChange`, `noChangeLimit`, the unchanged-turn branch in `runRounds` that skips the gate and writes `unchanged` feedback, and the `gateBudgetStop` stop with its message. Replace the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote`. Cover the scenarios under "No-op fix turns", "One read-only turn", "First turn already complete", "Note-only turn", and "Resume". Update `docs/concepts/orchestrated-runs.md` for the new stop and `docs/reference/run-state.md` for the saved counter.

- Exported `gate.Snapshot` and `gate.ChangedPaths` and switched the gate's own callers to them.
- Added `Budgets.NoChange` (`no_change` in state) and `noChangeLimit = 2`; `clearGateFailures` and `resetGateFailures` both zero it.
- Added the unchanged fix-turn branch through `runRoundWorkStep`: it snapshots around the work step, ignores the change folder's `handoffs/` writes, skips the gate, spends an attempt, and writes the `unchanged` feedback. A changed turn resets the counter, and `gateBudgetStop` stops at the limit with the designed message.
- Replaced the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote` (`none`, `repeated`, `unchanged`) and worded the unchanged note in `mergeFeedback`.
- Added coverage for no-op fix turns, one read-only turn, an already-complete first turn, a note-only turn, and resume. Updated the integration fixtures to write progress markers on stuck turns so the existing verify-budget tests still reach their stops. Updated both named docs.

## Deviations

### Task 2

None. The design's context named `gate.worktreeSnapshot`; corrected it in place to `gate.Snapshot`.

## Open issues

None.

## Next-phase notes

### Task 2

The guard lives in `runRounds`, so changing `workerAttempt` for per-turn pre-checks does not alter it. A pre-check stop happens before the work step returns, so no snapshot comparison runs for that turn. `progressChanged` depends on the lane's worktree and change store; keep both set when building lanes in tests.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/run-state.md`
- `internal/gate/gate.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/review.go`
- `internal/orchestrate/review_test.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/round_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 7.7s, test 1m20s, docs 1.4s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
