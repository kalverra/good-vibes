# Task 3

## Done

- Gave `runVerify` and `verifyAttempt` a `logName` parameter, updated all callers (`task`, `reviewPhase`, `integrateCombinedTree`, and `integrateGroup`), and deleted `l.verifyName`.
- Moved `integrateGroup` onto `runRounds` using `GroupState.Round` and `GroupState.Budgets`, the `begin` hook mirroring `Group.Round` into `run.Round` and saving, and `clearTaskFeedback` (plus error-path `clearTask` calls) for failure paths.
- Deleted `integrateGroup`'s `l.budget` set and reset; `l.budgets()` now reads `&r.run.Group.Budgets` from `l.active`.
- Verified `golangci-lint run ./internal/orchestrate/...` (0 issues) and `go test ./internal/orchestrate/...` (including round trace golden and parallel group tests) pass.

## Deviations

- Used `fileFeedback{l: l, label: integrationLabel(group)}` wrapped in `clearTaskFeedback` so `gateBudgetStop` keeps `group "<name>"` while `failAttempt` keeps `integration of group "<name>"`.

## Open issues

None.

## Next-phase notes

- `l.budget` and `l.failsLimit` remain in `lane` only for `finalGate` and can be removed once `finalGate` moves onto `runRounds` in Task 4.
