# Task 2 notes

## Done

- Added `PreCheckExec` to `orchestrate.Options` and called `implement.RunPreChecks` in `Start` after the repository and
  dependency gates and before `NewStore`, the run claim, the record, and worktree setup.
- Starts and resumes now run the current merged user and project checks; a failure creates no record or worktree and
  leaves a resumed run's saved state, worktree, and stop reason untouched.
- Added orchestration tests for start pass/failure, resume pass/failure, no new record or worktree, unchanged saved
  state, dependency ordering, and one execution per attempt. Added CLI tests proving start and resume `--print` run no
  check.
- Documented start, resume, and print behavior in `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Phase 2 is the last design task. Verification cases are covered by `internal/orchestrate/precheck_test.go` and the
  `--print` tests in `internal/cli/implement_test.go`; close-out should record that readiness now gates both execution
  paths.
- Keep `RunPreChecks` out of `runOrchestrated`; `Start` owns the single call so direct library callers are covered and
  each attempt executes every check once.

## Commit

Gate orchestrated starts and resumes

Orchestrated starts and resumes could launch agents in an unprepared environment even though a single session was gated. Running the same merged readiness checks before the run claim makes both paths fail fast with remedies while leaving existing run state untouched.
