# Phase 1: Phase 1: Order-proof failure fingerprint

## Done

### Task 1: Make `Result.Fingerprint` hash sorted, deduplicated, normalized lines per failed check and drop `(cached)` markers in `NormalizeOutput`. Add `Budgets.repeatsLast` and use it in `runRoundVerify` for the "same failure" note instead of `Repeats >= 1`. Add the glossary term `Failure fingerprint`, and update `docs/concepts/orchestrated-runs.md` where it describes the repeat stop and the feedback note.

- `Result.Fingerprint` now hashes each failed check's normalized output as trimmed, deduplicated, sorted lines, so output order and repeated lines no longer change the hash.
- `NormalizeOutput` drops `(cached)` markers in addition to durations and `ok pkg 1.2s` timings.
- Added `Budgets.repeatsLast`, and `runRoundVerify` uses it for the "same failure" note instead of `Repeats >= 1`.
- Added the `Failure fingerprint` glossary term and updated `docs/concepts/orchestrated-runs.md` for the repeat stop and the feedback note.
- Added tests for reordered, duplicated, and cached output, for the three-reordered-failures stop, and for the honest repeat note.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 1

The phase guard can rely on `repeatsLast` for fingerprint comparison. `Budgets.Repeats` still counts identical failures for the three-in-a-row stop; only the feedback note changed to compare against the last failure.

## Files touched

- `GLOSSARY.md`
- `docs/concepts/orchestrated-runs.md`
- `internal/gate/gate.go`
- `internal/gate/gate_test.go`
- `internal/orchestrate/round.go`
- `internal/orchestrate/round_test.go`
- `internal/orchestrate/state.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 8.7s, test 1m28.8s, docs 1.4s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
