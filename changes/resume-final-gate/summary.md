---
slug: resume-final-gate
run: 20261116-180556-resume-final-gate
outcome: done
generated: 2026-11-16T18:32:16Z
---

# Run summary: resume-final-gate

## Outcome

- Status: done
- Branch: resume-final-gate
- Final verdict: claude@claude-sonnet-5-5 approved (issues: 0)

## Totals

- Tasks: 4 of 4
- Phases: 2
- Checkpoints: 5
- Duration: 21m21s
- Cost: $—
- Fresh input tokens: 0
- Cache read tokens: 0
- Cache write tokens: 0
- Output tokens: 0

## Phases

### Phase 1: Resume preview and brief for post-task stops

Tasks:

- [x] Add `implement.InspectResume` and harden `Brief.Focus` for completed TODOs, keeping `implement.Inspect` strict for new runs, with unit tests in `internal/implement`.
- [x] Update `cli.chooseResume`, `cli.printRunPlan`, and `tui.ResumeInfo` / `tui.roleForm` so runs stopped in `final-review` or parallel-group integration open the resume preview cleanly on the active stage, with CLI and TUI tests.

Phase totals: 2 checkpoints, 6m55s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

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

### Phase 2: Allow `--max-rounds` on resume

Tasks:

- [x] Allow `--max-rounds` (>= 1) alongside `--resume` / `--run` in `internal/cli/implement.go`, update `PlanResume` and `runner.applyRunRoles` in `internal/orchestrate` to apply and persist the overridden `MaxRounds` on both `Roles` and `Final`, and verify with end-to-end resume tests.
- [x] Docs: update `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` to document resuming stopped final-gate/integration runs and using `--max-rounds` on `--resume` / `--run`.

Phase totals: 3 checkpoints, 14m26s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: task-3, task-4, final Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Allow `--max-rounds` (>= 1) alongside `--resume` / `--run` in `internal/cli/implement.go`, update `PlanResume` and `runner.applyRunRoles` in `internal/orchestrate` to apply and persist the overridden `MaxRounds` on both `Roles` and `Final`, and verify with end-to-end resume tests.

- Removed `maxRoundsSet` from `implementFlags.impliesNewRun()` (keeping it in `impliesOrchestrated()`), validated `--max-rounds >= 1`, passed the override into `orchestrate.LoadResumePlan`, and printed `max rounds <N>` in `printRunPlan` on resume in `internal/cli/implement.go`.
- Added `MaxRounds` to `ResumeInput`, `PlanResume`, and `LoadResumePlan` in `internal/orchestrate/resume.go` so an explicit `--max-rounds` (> 0) overrides both `plan.Roles.MaxRounds` and `plan.Final.MaxRounds`.
- Updated `runner.applyRunRoles` in `internal/orchestrate/run.go` so a same-agent resume adopts `planRoles.MaxRounds` when it differs from `saved.MaxRounds` and persists `r.run.Roles = &saved` while keeping existing conversations.
- Added unit and end-to-end resume tests in `internal/orchestrate/resume_test.go`, `internal/orchestrate/run_internal_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_internal_test.go`, and `internal/cli/implement_test.go`.

### Task 4: Docs: update `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` to document resuming stopped final-gate/integration runs and using `--max-rounds` on `--resume` / `--run`.

- Updated `docs/reference/commands.md` to document resuming runs stopped in `final gate` or `integration` when all tasks are checked, focusing the `Final gate` row on final-gate resumes, passing `--max-rounds` (`>= 1`) with `--resume` / `--run`, and `--print --resume` output.
- Updated `docs/concepts/orchestrated-runs.md` across the Picking agents, Styles/profiles/tiers, and Final gate sections to cover post-task resume preview behavior and overriding/persisting `max_rounds` on both the run and final gate via `--max-rounds` on resume.
- Verified with `good-vibes verify docs` (`good-vibes docs lint` passed).

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none
