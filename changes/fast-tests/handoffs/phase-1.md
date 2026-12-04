# Phase 1: Phase 1: Make tests hermetic and sleep-free

## Done

### Task 1: Default the cli test harness's model discovery to a fake catalog so no cli test starts `agy` or `opencode`, and keep tests that set their own `discover` working

- `newHarness` now defaults `discover` to a fixed catalog with `claude` and `opencode`, so no cli test probes an installed harness binary.
- Tests that set their own `discover` still override the default.
- `go test -count=1 ./internal/cli/` passes, and with failing `agy`/`opencode` stubs first on `PATH` the stubs record no calls.

### Task 2: Add `Now` to `implement.PreCheckOptions`, pass orchestrate's `Options.Now` through both pre-check call sites, and replace the two slow-check sleeps with a fake clock

- `implement.PreCheckOptions` gains `Now func() time.Time`; nil still means `time.Now`, and `RunPreChecks` uses it to time both configured and built-in checks.
- `orchestrate.Start` passes `Options.Now` at start/resume, and `lane.checkEnvironment` passes it for each-turn checks; `cli` passes nil.
- The two slow-check tests advance a fake clock inside `Exec` instead of sleeping, so `TestRunPreChecksWarnsAboutSlowCheck` finishes in about 0 ms and `TestEachTurnPreCheckReportsSlowCheck` no longer waits 2 s.

## Deviations

None.

## Open issues

### Task 1

The repo's `conventional-commits` ADR had broken relative links after the area-folder move and a duplicate "Alternatives considered" heading. Corrected them in place so the repo-wide markdown check passes.

## Next-phase notes

### Task 1

The fake catalog is the default only for the cli test harness. Tests that assert specific installed harnesses or models still set their own hook. Other packages do not use this helper.

### Task 2

The orchestrate pre-check test helper now has a clock-taking variant, `startWithPreCheckClock`; the existing helpers still use `fixedNow`. Phase 2's worker-turn changes do not touch this.

## Files touched

- `docs/decisions/docs/commit-provenance.md`
- `docs/decisions/runs/conventional-commits.md`
- `internal/cli/cli_test.go`
- `internal/implement/precheck.go`
- `internal/implement/precheck_test.go`
- `internal/orchestrate/lane.go`
- `internal/orchestrate/precheck_test.go`
- `internal/orchestrate/run.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: lint 7.5s, test 1m23.8s, tidy 0s; skipped: gv-fix (no matching files), markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 1
