# Task 2: Phase 2: Stop unchanged fix turns

## Done

- Exported `gate.Snapshot` and `gate.ChangedPaths` and switched the gate's own callers to them.
- Added `Budgets.NoChange` (`no_change` in state) and `noChangeLimit = 2`; `clearGateFailures` and `resetGateFailures` both zero it.
- Added the unchanged fix-turn branch through `runRoundWorkStep`: it snapshots around the work step, ignores the change folder's `handoffs/` writes, skips the gate, spends an attempt, and writes the `unchanged` feedback. A changed turn resets the counter, and `gateBudgetStop` stops at the limit with the designed message.
- Replaced the `repeated bool` on `feedbackSink.verifyFailed` with `failureNote` (`none`, `repeated`, `unchanged`) and worded the unchanged note in `mergeFeedback`.
- Added coverage for no-op fix turns, one read-only turn, an already-complete first turn, a note-only turn, and resume. Updated the integration fixtures to write progress markers on stuck turns so the existing verify-budget tests still reach their stops. Updated both named docs.

## Deviations

None. The design's context named `gate.worktreeSnapshot`; corrected it in place to `gate.Snapshot`.

## Open issues

None.

## Next-phase notes

The guard lives in `runRounds`, so changing `workerAttempt` for per-turn pre-checks does not alter it. A pre-check stop happens before the work step returns, so no snapshot comparison runs for that turn. `progressChanged` depends on the lane's worktree and change store; keep both set when building lanes in tests.

## Commit

Stop fix turns that change nothing

A worker after a failed gate could spin without touching the tree while every attempt re-ran the same gate and spent another verify failure. The loop now skips the gate on an unchanged fix turn and stops after two, so a stuck worker surfaces with its transcript instead of draining the budget.
