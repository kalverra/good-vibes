# Task 4: Final-gate and integration worker commit notes

## Done

- Added optional `NotePath` to `integrationPrompt` and `finalWorkerPrompt` in `internal/orchestrate/prompt.go`, with `## Commit note` guidance in `internal/orchestrate/prompts/integration.md` and `internal/orchestrate/prompts/final-worker.md`.
- Added `finalFixNotePath` and `integrateNotePath` helpers in `internal/orchestrate/lane.go` using `change.FinalFixNoteName` and `change.IntegrateNoteName`.
- Wired `finalWorkerTurn` and `saveFinalCheckpoint` in `internal/orchestrate/final.go`, and `integrateGroup` and `saveIntegrationCheckpoint` in `internal/orchestrate/integrate.go`, to pass `NotePath` and parse `## Commit` into `Checkpoint.CommitSubject` and `Checkpoint.CommitBody` (leaving them empty when absent so `CommitPlans` uses its deterministic fallbacks).
- Added template and end-to-end run tests in `internal/orchestrate/prompt_templates_test.go` and `internal/orchestrate/run_test.go` covering both `## Commit` note capture and omitted-note fallbacks.

## Deviations

- The integration worker prompt template is `internal/orchestrate/prompts/integration.md`, not `prompts/integration-worker.md` as named in the task description and design.

## Open issues

- None.

## Next-phase notes

- All four checkpoint writers (task, phase-fix, integration, final) and parallel lane landing now populate `CommitSubject` and `CommitBody` when worker notes include `## Commit`.

## Commit

Capture commit notes for final and integration checkpoints

Adds optional NotePath and commit-note guidance to the final-worker and integration prompts and parses their notes at checkpoint time with deterministic fallbacks when omitted.
