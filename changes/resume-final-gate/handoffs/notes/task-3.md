## Done

- Removed `maxRoundsSet` from `implementFlags.impliesNewRun()` (keeping it in `impliesOrchestrated()`), validated `--max-rounds >= 1`, passed the override into `orchestrate.LoadResumePlan`, and printed `max rounds <N>` in `printRunPlan` on resume in `internal/cli/implement.go`.
- Added `MaxRounds` to `ResumeInput`, `PlanResume`, and `LoadResumePlan` in `internal/orchestrate/resume.go` so an explicit `--max-rounds` (> 0) overrides both `plan.Roles.MaxRounds` and `plan.Final.MaxRounds`.
- Updated `runner.applyRunRoles` in `internal/orchestrate/run.go` so a same-agent resume adopts `planRoles.MaxRounds` when it differs from `saved.MaxRounds` and persists `r.run.Roles = &saved` while keeping existing conversations.
- Added unit and end-to-end resume tests in `internal/orchestrate/resume_test.go`, `internal/orchestrate/run_internal_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_internal_test.go`, and `internal/cli/implement_test.go`.

## Deviations

- Updated `orchestrate.LoadResumePlan` directly to take `maxRounds int` alongside `teams int` (updating its 3 call sites) rather than adding a separate `LoadResumePlanWithOptions` helper, keeping `LoadResumePlan` as the single entry point.
- Updated `TestApplyRunRolesResumeSameAgentsKeepsSavedBudget` in `internal/orchestrate/run_internal_test.go` to `TestApplyRunRolesResumeSameAgentsAdoptsPlanBudget` to reflect the new budget adoption behavior on same-agent resume.

## Open issues

- None.

## Next-phase notes

- None.
