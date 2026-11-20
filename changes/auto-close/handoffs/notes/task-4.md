## Done

- Added `closeCommitMessage` and `closeADRPath` in `internal/orchestrate/commit.go` and updated `taskPlans`, `phasePlans`, and `squashPlans` to handle `Checkpoint.Close` (separate final commit with `Change`/`ADR`/`Ticket` trailers and no `Phase` trailer under `PerTask` and `PerPhase`; folded into the single commit with a `- Close: wrote <ADRPath> and removed changes/<slug>/` bullet under `PerSquash`).
- Updated `checkpointsForPhase` in `internal/orchestrate/summary.go` to skip `Checkpoint.Close` so phase checkpoint counts and checkpoint lists exclude the post-run close checkpoint.
- Added unit tests in `internal/orchestrate/commit_test.go` (`TestCommitPlansCloseCheckpoint`, `TestCommitPlansAutoClosePreCloseTreesRetainChangeFiles`) verifying commit messages, trailers, and that pre-close trees retain `proposal.md` and `design.md` while the close tree contains the ADR and removes `changes/<slug>/`.
- Added `TestBuildSummaryExcludesCloseCheckpointFromPhaseCounts` in `internal/orchestrate/summary_test.go`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.
