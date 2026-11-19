# Task 3

## Done

- Added `ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go`, keeping `CheckTaskNote` and `AssembleHandoff` unchanged, with unit tests in `internal/change/handoff_test.go`.
- Added `## Commit` guidance to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go` via shared `commitNoteGuidance` and updated `TestRenderNotePrompts` in `internal/orchestrate/prompt_checks_test.go`.
- Wired `lane.approve` and `lane.checkpointPhaseFix` in `internal/orchestrate/lane.go` to parse `## Commit` from task and phase-fix notes into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody`.
- Wired `runner.landLane` and `runner.saveCheckpoint` in `internal/orchestrate/group.go` (using `laneCommitSummary`) to set `CommitSubject` to the cleaned phase name and `CommitBody` to a bullet list of the lane's task subjects and why lines, with unit and run tests in `internal/orchestrate/run_internal_test.go` and `internal/orchestrate/run_test.go`.
- Prevented `orchestrate` tests from opening Zed/Herdr windows by setting `cfg.Implement.Runner = config.RunnerHeadless` in `newRunProjectWithDesign` (`internal/orchestrate/run_test.go`) and `environ: []string{}` for the plain-terminal case in `TestEnsureWallStaysQuietOutsideTheDesktopApp` (`internal/orchestrate/wall_test.go`).

## Deviations

- `approveTask` in the design/task prompt corresponds to `lane.approve` in `internal/orchestrate/lane.go`.
- Added `commitSubject, commitBody` parameters to `runner.saveCheckpoint` in `internal/orchestrate/group.go` and passed `"", ""` from `saveIntegrationCheckpoint` in `internal/orchestrate/integrate.go` until Task 4 wires integration notes.

## Open issues

None.

## Next-phase notes

- Task 4 can wire `change.IntegrateNoteName` and `change.FinalFixNoteName` into `integrate.go` (replacing the `"", ""` args to `saveCheckpoint`) and `final.go`.

## Commit

Capture commit prose from task, phase-fix, and parallel-lane notes

Populates checkpoint CommitSubject and CommitBody from worker ## Commit sections and lane summaries so CommitPlans uses worker-written intent instead of raw TODO text. Also isolates orchestrate tests from the host HC_TERMINAL_ID environment so test runs do not open Zed windows.
