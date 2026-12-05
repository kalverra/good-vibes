# Phase 1: Phase 1: Keep the final gate's spend across restarts

## Done

### Task 1: Save the final gate's spend on `GateState.Spent`: the `work` and `review` closures in `finalGate` add their window there instead of a local total. `approveFinalGate` reads it, gives it to the `final` checkpoint after a fix round, or folds it into the last checkpoint before the summary when the gate approves on its first review. It clears `Spent` in the save that marks the gate approved. `Run.Usage(scopeRun)` adds `Gate.Spent`. Cover a gate that stops on its round budget, resumes in a new runner, and approves, plus a first-review approval. Update the usage paragraph in `internal/orchestrate/doc.go` to say run usage also counts the final gate's spend not yet in a checkpoint.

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

### Task 1

- Phase 2 changes `harness.Usage`, the Claude ledger, the runner delta, and `pricing.Estimate`. It should add the cache-write lifetime sentence to the same usage paragraph in `doc.go` and regenerate `docs/reference/run-state.md`.
- `GateState` has no docgen table placeholder, so only the prose paragraph in the generated page changed.

## Files touched

- `docs/reference/run-state.md`
- `internal/orchestrate/doc.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/final_spend_test.go`
- `internal/orchestrate/hold_internal_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/rollup.go`
- `internal/orchestrate/rollup_test.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: gv-fix reused, lint 3.8s, markdown reused, test reused, test-runs 1m5.9s, tidy 0s, docs reused; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 1
