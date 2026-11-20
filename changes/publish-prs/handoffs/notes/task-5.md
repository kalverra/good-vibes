## Done

- Added `LandOpenPR`, `LandPRResult`, `OpenPR`, `PRLabel`, and `publishCommand` (`tea.Exec` handoff) to `internal/tui/land.go`, binding `o` in the ready view while keeping `o` as `LandOverwrite` in the recovery view and returning errors to `m.note`.
- Extracted `publishRuns` and `publishSingleRun` in `internal/cli/publish.go` and wired `OpenPR` / `PRLabel` into `landSession` and `config.LandPR` (soft-failing with a warning naming `good-vibes pr <slug>`) into `applyLand` in `internal/cli/land.go`.
- Added TUI tests in `internal/tui/land_test.go` (`TestLandScreenOpenPR`, `TestLandScreenOpenPRErrorKeepsScreen`, `TestLandScreenRecoveryKeepsOForOverwrite`) and CLI tests in `internal/cli/land_test.go` (`TestApplyLandScreenOpenPRAutoClosedKeepsMainOnMain`, `TestApplyLandUnattendedPRAndSoftFail`).

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Wire Open PR into landing screen and land = "pr"

Letting developers push and open a pull request directly from the post-run landing screen or automatically via implement.final.land = "pr" removes manual git push and gh pr create steps while keeping main untouched and preventing publish failures from failing a finished run.
