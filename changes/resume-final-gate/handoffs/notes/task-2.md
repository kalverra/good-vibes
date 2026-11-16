# Task 2

## Done

- Added `Stage string` to `tui.ResumeInfo` (`internal/tui/preview.go`) and updated `roleForm` (`internal/tui/form.go`) via `resumeSummary` so both wide (`renderHeader`) and narrow (`renderResume`) layouts display `run <id> · <stage> · round <round>` when `Stage != ""`.
- Updated `roleForm.initScope` to default to `scopeFinal` with `focusAgents` when `ResumeInfo.Stage == "final gate"` and `f.final != nil`.
- Updated `cli.chooseResume` (`internal/cli/implement.go`) to call `implement.InspectResume`, populate `ResumeInfo.Stage` (`"final gate"` or `"integration"`) and `ResumeInfo.Round` (`Gate.Round` or `Group.Round`), and skip `Brief.Focus(run.Phase, run.Task)` when resuming a post-task stage so the brief stays on the post-task state.
- Updated `cli.printRunPlan` (`internal/cli/implement.go`) to print `final gate (<stage>) round <round>` or `integration (<group>) round <round>` for runs stopped in those stages.
- Added CLI tests (`TestImplementResumePreviewFinalGate`, `TestImplementResumePreviewIntegration`, `TestImplementPrintResumeStages` in `internal/cli/implement_test.go`) and TUI tests (`TestRoleFormResumeFinalGateStage`, `TestRoleFormResumeIntegrationStage` in `internal/tui/tui_test.go`).

## Deviations

- Skipped calling `brief.Focus(run.Phase, run.Task)` in `cli.chooseResume` when `resumeStage(run) != ""` because `run.Phase`/`run.Task` can still point to an already-completed task (e.g. `1, 1`), which would otherwise repopulate `Brief.Next` with a finished task instead of leaving `Brief` at the post-task state from `implement.InspectResume`.

## Open issues

- None.

## Next-phase notes

- Phase 2 can now wire `--max-rounds` through `implementFlags`, `orchestrate.LoadResumePlan`/`PlanResume`, and `runner.applyRunRoles`, and add `max rounds` output to `printRunPlan` on resume if desired.
