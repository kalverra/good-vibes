# Phase 2: Phase 2: Gate orchestrated starts and resumes

## Done

### Task 2: Run the same pre-checks in `orchestrate.Start` after repo and dependency gates and before the run claim, using an injected execution seam. Test new-start and resume pass/failure, no new record or worktree on failure, an unchanged saved run on failed resume, dependency-gate ordering, exactly one execution per attempt, and no execution under `--print`. Update `docs/concepts/orchestrated-runs.md` and `docs/reference/commands.md` with the start/resume and print behavior.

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

### Task 2

- Phase 2 is the last design task. Verification cases are covered by `internal/orchestrate/precheck_test.go` and the
  `--print` tests in `internal/cli/implement_test.go`; close-out should record that readiness now gates both execution
  paths.
- Keep `RunPreChecks` out of `runOrchestrated`; `Start` owns the single call so direct library callers are covered and
  each attempt executes every check once.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/reference/commands.md`
- `internal/cli/implement_test.go`
- `internal/orchestrate/precheck_test.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-2
- Verify: verify passed: lint 6.8s, test 1m4.3s, docs 1.2s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
