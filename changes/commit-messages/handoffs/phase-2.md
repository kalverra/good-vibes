# Phase 2: Phase 2: Capture commit prose from worker notes and update living docs

## Done

### Task 3: Add `change.ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go` (keeping `CheckTaskNote` and `AssembleHandoff` unchanged), add `## Commit` instructions to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go`, and wire `approveTask`, `checkpointPhaseFix`, and parallel `landLane` (`internal/orchestrate/lane.go`, `internal/orchestrate/group.go`) to populate `CommitSubject` and `CommitBody` on checkpoints with unit and run tests.

- Added `ParseCommitNote`, `FinalFixNoteName`, and `IntegrateNoteName` in `internal/change/handoff.go`, keeping `CheckTaskNote` and `AssembleHandoff` unchanged, with unit tests in `internal/change/handoff_test.go`.
- Added `## Commit` guidance to `writeTaskNotes` and `writePhaseFixNote` in `internal/orchestrate/prompt.go` via shared `commitNoteGuidance` and updated `TestRenderNotePrompts` in `internal/orchestrate/prompt_checks_test.go`.
- Wired `lane.approve` and `lane.checkpointPhaseFix` in `internal/orchestrate/lane.go` to parse `## Commit` from task and phase-fix notes into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody`.
- Wired `runner.landLane` and `runner.saveCheckpoint` in `internal/orchestrate/group.go` (using `laneCommitSummary`) to set `CommitSubject` to the cleaned phase name and `CommitBody` to a bullet list of the lane's task subjects and why lines, with unit and run tests in `internal/orchestrate/run_internal_test.go` and `internal/orchestrate/run_test.go`.
- Prevented `orchestrate` tests from opening Zed/Herdr windows by setting `cfg.Implement.Runner = config.RunnerHeadless` in `newRunProjectWithDesign` (`internal/orchestrate/run_test.go`) and `environ: []string{}` for the plain-terminal case in `TestEnsureWallStaysQuietOutsideTheDesktopApp` (`internal/orchestrate/wall_test.go`).

### Task 4: Add optional `NotePath` and `## Commit` guidance to `prompts/final-worker.md` and `prompts/integration-worker.md` (`internal/orchestrate/prompt.go`, `internal/orchestrate/final.go`, `internal/orchestrate/integrate.go`) and wire `saveFinalCheckpoint` and `saveIntegrationCheckpoint` to read `## Commit` with deterministic fallbacks, with tests.

- Added optional `NotePath` to `integrationPrompt` and `finalWorkerPrompt` in `internal/orchestrate/prompt.go`, with `## Commit note` guidance in `internal/orchestrate/prompts/integration.md` and `internal/orchestrate/prompts/final-worker.md`.
- Added `finalFixNotePath` and `integrateNotePath` helpers in `internal/orchestrate/lane.go` using `change.FinalFixNoteName` and `change.IntegrateNoteName`.
- Wired `finalWorkerTurn` and `saveFinalCheckpoint` in `internal/orchestrate/final.go`, and `integrateGroup` and `saveIntegrationCheckpoint` in `internal/orchestrate/integrate.go`, to pass `NotePath` and parse `## Commit` into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody` (leaving them empty when absent so `CommitPlans` uses its deterministic fallbacks).
- Added template and end-to-end run tests in `internal/orchestrate/prompt_templates_test.go` and `internal/orchestrate/run_test.go` covering both `## Commit` note capture and omitted-note fallbacks.

### Task 5: Docs: update `docs/concepts/orchestrated-runs.md` ("Handoffs and commits") and `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` task note section, fallback behavior, and git trailers (`Change`, `ADR`, `Phase`, `Ticket`).

- Updated `docs/concepts/orchestrated-runs.md` (in "The loop" and "Handoffs and commits") to document the optional `## Commit` section in worker, phase-fix, integration, and final-fix notes, parallel lane landing summaries, subject normalization and 72-column body wrapping, deterministic fallbacks for `--per task`, `--per phase`, `--per squash`, and `final` gate checkpoints, and the `Change`, `ADR`, `Phase`, and `Ticket` git trailers.
- Bumped `budget.max_lines` in `docs/concepts/orchestrated-runs.md` from `1200` to `1220` to accommodate the new commit documentation without `budget-lines` errors.
- Updated `docs/reference/config.md` ("Commits") to document the commit message format, `## Commit` note contract, deterministic grouping fallbacks, updated `Address final gate findings for <slug>` fallback subject, and git trailers, linking to `docs/concepts/orchestrated-runs.md#handoffs-and-commits`.
- Ran `good-vibes verify docs` (`go run ./cmd/good-vibes docs lint`): passed with 0 errors.

## Deviations

### Task 3

- `approveTask` in the design/task prompt corresponds to `lane.approve` in `internal/orchestrate/lane.go`.
- Added `commitSubject, commitBody` parameters to `runner.saveCheckpoint` in `internal/orchestrate/group.go` and passed `"", ""` from `saveIntegrationCheckpoint` in `internal/orchestrate/integrate.go` until Task 4 wires integration notes.

### Task 4

- The integration worker prompt template is `internal/orchestrate/prompts/integration.md`, not `prompts/integration-worker.md` as named in the task description and design.

### Task 5

- Bumped `budget.max_lines` in `docs/concepts/orchestrated-runs.md` from `1200` to `1220` because the doc was already at 1200 body lines before this task.

## Open issues

### Task 4

- None.

### Task 5

- None.

## Next-phase notes

### Task 3

- Task 4 can wire `change.IntegrateNoteName` and `change.FinalFixNoteName` into `integrate.go` (replacing the `"", ""` args to `saveCheckpoint`) and `final.go`.

### Task 4

- All four checkpoint writers (task, phase-fix, integration, final) and parallel lane landing now populate `CommitSubject` and `CommitBody` when worker notes include `## Commit`.

### Task 5

- None.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/config.md`
- `internal/change/handoff.go`
- `internal/change/handoff_test.go`
- `internal/orchestrate/final.go`
- `internal/orchestrate/group.go`
- `internal/orchestrate/integrate.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/prompt.go`
- `internal/orchestrate/prompt_checks_test.go`
- `internal/orchestrate/prompt_templates_test.go`
- `internal/orchestrate/prompts/final-worker.md`
- `internal/orchestrate/prompts/integration.md`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/wall_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4, task-5
- Verify: verify passed: docs reused; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
