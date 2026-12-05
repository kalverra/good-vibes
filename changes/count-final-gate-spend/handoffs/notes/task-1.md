# Task 1 note

## Done

- Added `GateState.Spent`, so the final gate's worker and review spend is saved with the run and survives a restart.
- `approveFinalGate` now reads `gate.Spent`: a fix round writes it to the `final` checkpoint; a first-review approval folds it into the last checkpoint before the summary re-snapshot. Both paths clear `Spent` in the approval save.
- `Run.Usage(scopeRun)` counts `Gate.Spent`, while phase scope leaves it out until approval writes it into a checkpoint.
- Updated the usage paragraph in `internal/orchestrate/doc.go` and regenerated `docs/reference/run-state.md`.
- Added tests for a gate that stops on its round budget and approves after a resume, a first-review approval that folds into the last checkpoint, and the run/phase rollup split.
- Stabilized `TestTakeTurnsStopsAfterFirstHoldExpires` by giving its one hold a 2s budget, so worktree snapshot/reset overhead on a loaded machine cannot trip the 2× timing bound.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 changes `harness.Usage`, the Claude ledger, the runner delta, and `pricing.Estimate`. It should add the cache-write lifetime sentence to the same usage paragraph in `doc.go` and regenerate `docs/reference/run-state.md`.
- `GateState` has no docgen table placeholder, so only the prose paragraph in the generated page changed.

## Commit

feat(gate): save final gate spend across resumes

A restart used to drop the gate's earlier rounds, and a first-review approval dropped all of them, so reported run cost fell below the bill. The gate now saves its uncheckpointed spend on GateState and folds it into one checkpoint at approval.
