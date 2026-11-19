# Phase 3: Phase 3: Integration runs on the loop

## Done

### Task 3: Give `runVerify` a log-name parameter and delete `l.verifyName`. Move `integrateGroup` onto `runRounds` with `GroupState` counters, the `begin` hook that mirrors the round into the run record, and `clearTask` on failure paths. Delete the integration's `l.budget` set and reset. The golden and the parallel group tests pass unchanged.

- Gave `runVerify` and `verifyAttempt` a `logName` parameter, updated all callers (`task`, `reviewPhase`, `integrateCombinedTree`, and `integrateGroup`), and deleted `l.verifyName`.
- Moved `integrateGroup` onto `runRounds` using `GroupState.Round` and `GroupState.Budgets`, the `begin` hook mirroring `Group.Round` into `run.Round` and saving, and `clearTaskFeedback` (plus error-path `clearTask` calls) for failure paths.
- Deleted `integrateGroup`'s `l.budget` set and reset; `l.budgets()` now reads `&r.run.Group.Budgets` from `l.active`.
- Verified `golangci-lint run ./internal/orchestrate/...` (0 issues) and `go test ./internal/orchestrate/...` (including round trace golden and parallel group tests) pass.

## Deviations

### Task 3

- Used `fileFeedback{l: l, label: integrationLabel(group)}` wrapped in `clearTaskFeedback` so `gateBudgetStop` keeps `group "<name>"` while `failAttempt` keeps `integration of group "<name>"`.

## Open issues

None.

## Next-phase notes

### Task 3

- `l.budget` and `l.failsLimit` remain in `lane` only for `finalGate` and can be removed once `finalGate` moves onto `runRounds` in Task 4.

## Files touched

- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`

## Run log

- Mode: 
- Checkpoints: task-3
- Verify: verify passed: lint 6s, test 51s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
