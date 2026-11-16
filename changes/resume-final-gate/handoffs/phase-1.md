# Phase 1: Phase 1: Resume preview and brief for post-task stops

## Done

### Task 1: Add `implement.InspectResume` and harden `Brief.Focus` for completed TODOs, keeping `implement.Inspect` strict for new runs, with unit tests in `internal/implement`.

- Added `implement.InspectResume` in `internal/implement/implement.go`, sharing validation and brief construction with `implement.Inspect` via `inspect(..., allowDone bool)`.
- When all TODO tasks are ticked, `InspectResume` returns a `Brief` with `Done == Total`, all `todo.Phases`, `Phase` set to the last phase with tasks (via `lastPhase`), and an empty `Next` task, while `Inspect` continues to return `allTasksDoneError`.
- Hardened `Brief.Focus(phase, task)` so out-of-range tasks clear `Next` instead of leaving a stale task from another phase, and missing phases fall back to the last phase when `Phases` or `Phase.Number` is unset while preserving populated briefs.
- Added `TestInspectResumeAllTasksDone` and `TestInspectResumeOpenTasksAndInvalid` in `internal/implement/implement_test.go`.

### Task 2: Update `cli.chooseResume`, `cli.printRunPlan`, and `tui.ResumeInfo` / `tui.roleForm` so runs stopped in `final-review` or parallel-group integration open the resume preview cleanly on the active stage, with CLI and TUI tests.

- Added `Stage string` to `tui.ResumeInfo` (`internal/tui/preview.go`) and updated `roleForm` (`internal/tui/form.go`) via `resumeSummary` so both wide (`renderHeader`) and narrow (`renderResume`) layouts display `run <id> · <stage> · round <round>` when `Stage != ""`.
- Updated `roleForm.initScope` to default to `scopeFinal` with `focusAgents` when `ResumeInfo.Stage == "final gate"` and `f.final != nil`.
- Updated `cli.chooseResume` (`internal/cli/implement.go`) to call `implement.InspectResume`, populate `ResumeInfo.Stage` (`"final gate"` or `"integration"`) and `ResumeInfo.Round` (`Gate.Round` or `Group.Round`), and skip `Brief.Focus(run.Phase, run.Task)` when resuming a post-task stage so the brief stays on the post-task state.
- Updated `cli.printRunPlan` (`internal/cli/implement.go`) to print `final gate (<stage>) round <round>` or `integration (<group>) round <round>` for runs stopped in those stages.
- Added CLI tests (`TestImplementResumePreviewFinalGate`, `TestImplementResumePreviewIntegration`, `TestImplementPrintResumeStages` in `internal/cli/implement_test.go`) and TUI tests (`TestRoleFormResumeFinalGateStage`, `TestRoleFormResumeIntegrationStage` in `internal/tui/tui_test.go`).

## Deviations

### Task 2

- Skipped calling `brief.Focus(run.Phase, run.Task)` in `cli.chooseResume` when `resumeStage(run) != ""` because `run.Phase`/`run.Task` can still point to an already-completed task (e.g. `1, 1`), which would otherwise repopulate `Brief.Next` with a finished task instead of leaving `Brief` at the post-task state from `implement.InspectResume`.

## Open issues

### Task 2

- None.

## Next-phase notes

### Task 1

- `internal/cli/implement.go` (`chooseResume`) can now call `implement.InspectResume` instead of `implement.Inspect` when building the resume preview `Brief`.

### Task 2

- Phase 2 can now wire `--max-rounds` through `implementFlags`, `orchestrate.LoadResumePlan`/`PlanResume`, and `runner.applyRunRoles`, and add `max rounds` output to `printRunPlan` on resume if desired.

## Files touched

- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/implement/implement.go`
- `internal/implement/implement_test.go`
- `internal/tui/form.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 4.1s, test 36.4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
