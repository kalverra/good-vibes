# Phase 1: Re-snapshot at phase end

## Done

- `endPhase` now re-snapshots the phase's last checkpoint after the handoff, run log, and reviewer notes are
  written, so replay carries them onto the branch.
- Added a test that the final checkpoint tree contains both phase handoffs.
- Updated the orchestrated-runs concept.

## Deviations

- None.

## Open issues

- A crash between writing the handoff and the re-snapshot leaves the old tree. A resume repeats phase end,
  so the next attempt records it.

## Files touched

- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `docs/concepts/orchestrated-runs.md`

## Next-phase notes

- None; the change is ready to close.
