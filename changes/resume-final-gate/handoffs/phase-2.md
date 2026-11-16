# Phase 2: Phase 2: Allow `--max-rounds` on resume

## Done

### Task 3: Allow `--max-rounds` (>= 1) alongside `--resume` / `--run` in `internal/cli/implement.go`, update `PlanResume` and `runner.applyRunRoles` in `internal/orchestrate` to apply and persist the overridden `MaxRounds` on both `Roles` and `Final`, and verify with end-to-end resume tests.

- Removed `maxRoundsSet` from `implementFlags.impliesNewRun()` (keeping it in `impliesOrchestrated()`), validated `--max-rounds >= 1`, passed the override into `orchestrate.LoadResumePlan`, and printed `max rounds <N>` in `printRunPlan` on resume in `internal/cli/implement.go`.
- Added `MaxRounds` to `ResumeInput`, `PlanResume`, and `LoadResumePlan` in `internal/orchestrate/resume.go` so an explicit `--max-rounds` (> 0) overrides both `plan.Roles.MaxRounds` and `plan.Final.MaxRounds`.
- Updated `runner.applyRunRoles` in `internal/orchestrate/run.go` so a same-agent resume adopts `planRoles.MaxRounds` when it differs from `saved.MaxRounds` and persists `r.run.Roles = &saved` while keeping existing conversations.
- Added unit and end-to-end resume tests in `internal/orchestrate/resume_test.go`, `internal/orchestrate/run_internal_test.go`, `internal/orchestrate/run_test.go`, `internal/cli/implement_internal_test.go`, and `internal/cli/implement_test.go`.

### Task 4: Docs: update `docs/reference/commands.md` and `docs/concepts/orchestrated-runs.md` to document resuming stopped final-gate/integration runs and using `--max-rounds` on `--resume` / `--run`.

- Updated `docs/reference/commands.md` to document resuming runs stopped in `final gate` or `integration` when all tasks are checked, focusing the `Final gate` row on final-gate resumes, passing `--max-rounds` (`>= 1`) with `--resume` / `--run`, and `--print --resume` output.
- Updated `docs/concepts/orchestrated-runs.md` across the Picking agents, Styles/profiles/tiers, and Final gate sections to cover post-task resume preview behavior and overriding/persisting `max_rounds` on both the run and final gate via `--max-rounds` on resume.
- Verified with `good-vibes verify docs` (`good-vibes docs lint` passed).

## Deviations

### Task 3

- Updated `orchestrate.LoadResumePlan` directly to take `maxRounds int` alongside `teams int` (updating its 3 call sites) rather than adding a separate `LoadResumePlanWithOptions` helper, keeping `LoadResumePlan` as the single entry point.
- Updated `TestApplyRunRolesResumeSameAgentsKeepsSavedBudget` in `internal/orchestrate/run_internal_test.go` to `TestApplyRunRolesResumeSameAgentsAdoptsPlanBudget` to reflect the new budget adoption behavior on same-agent resume.

## Open issues

### Task 3

- None.

## Next-phase notes

### Task 3

- None.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/orchestrate/resume.go`
- `internal/orchestrate/resume_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`

## Run log

- Mode: 
- Checkpoints: task-3, task-4
- Verify: verify passed: docs reused; skipped: lint (no matching files), test (no matching files), mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
