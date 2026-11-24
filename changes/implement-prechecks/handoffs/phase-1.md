# Phase 1: Phase 1: Gate single sessions with layered pre-checks

## Done

### Task 1: Add named `implement.pre_checks` config with user/project merging, same-name overrides, `disabled`, timeout validation, and the sequential readiness runner with aggregated failures. Wire it into single-session implement before harness resolution and `MarkStarted`, with tests for merging, validation, pass, failure, timeout, cancellation, and the unchanged proposal status. Add the `Pre-check` term to `GLOSSARY.md`; update `docs/reference/config.md` and `docs/concepts/implement-sessions.md`; amend `ARCHITECTURE.md`'s **Entry and flow** and **Config layering** sections for the new implement responsibility and config consumer.

- Added `implement.pre_checks.<name>` with `run`, `remedy`, optional `timeout` (default `10s`), and `disabled`. Names,
  required fields, and timeouts validate at load; layers merge by name so a project entry overrides only the leaves it
  sets. Added an embedded defaults example and the generated config-key row.
- Added `implement.RunPreChecks`, a sequential runner with an injectable exec seam. It sorts enabled checks, runs
  `sh -c` from the project root with the process environment, keeps going after failures, gives each check its own
  timeout, and returns one report with output and remedies. Caller cancellation returns the cancellation.
- Wired the runner into `runSingle` after `Prepare` and before harness resolution or `MarkStarted`, so a failed check
  leaves the proposal `designed`. `--print` still runs no command.
- Added tests for config merging, partial overrides, `disabled`, validation, runner ordering, pass, aggregated failure
  formatting, working directory and environment inheritance, timeout, cancellation, the single-session pass/fail paths,
  `--print`, and `config show --origin`.
- Added the `Pre-check` glossary term and updated `ARCHITECTURE.md`, `docs/reference/config.md`, and
  `docs/concepts/implement-sessions.md`. The config reference budget rose from 850 to 900 lines to hold the new section.

## Deviations

None.

## Open issues

### Task 1

- Orchestrated starts and resumes do not run pre-checks yet; that is Phase 2.
- The new docs describe the single-session gate, which is the path implemented in this phase. Phase 2 should extend the
  config reference and session docs if orchestrated behavior needs saying there.

## Next-phase notes

### Task 1

- Call `implement.RunPreChecks` from `orchestrate.Start` after the repo and dependency gates and before the run claim.
  Add `PreCheckExec` to `orchestrate.Options` as the seam and inject a fake in tests.
- Reuse `config.SortedPreCheckNames` and `config.PreCheckConfig.TimeoutDuration`; do not add a second runner.
- Keep the call out of `runOrchestrated` so checks run exactly once per attempt, and keep `--print` execution free.

## Files touched

- `ARCHITECTURE.md`
- `GLOSSARY.md`
- `docs/concepts/implement-sessions.md`
- `docs/reference/config.md`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/implement/precheck.go`
- `internal/implement/precheck_test.go`

## Run log

- Mode: 
- Checkpoints: task-1
- Verify: verify passed: lint 9.1s, test 1m9.1s, docs 2.3s; skipped: mod (no matching files)
- Rounds used: 1 of 2; verify failures: 0
