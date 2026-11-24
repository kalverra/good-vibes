# Task 1 notes

## Done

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

- Orchestrated starts and resumes do not run pre-checks yet; that is Phase 2.
- The new docs describe the single-session gate, which is the path implemented in this phase. Phase 2 should extend the
  config reference and session docs if orchestrated behavior needs saying there.

## Next-phase notes

- Call `implement.RunPreChecks` from `orchestrate.Start` after the repo and dependency gates and before the run claim.
  Add `PreCheckExec` to `orchestrate.Options` as the seam and inject a fake in tests.
- Reuse `config.SortedPreCheckNames` and `config.PreCheckConfig.TimeoutDuration`; do not add a second runner.
- Keep the call out of `runOrchestrated` so checks run exactly once per attempt, and keep `--print` execution free.

## Commit

Add layered readiness pre-checks

A single session now runs named, merged readiness commands before it resolves a harness or marks the change implementing, so a bad environment fails once with every remedy instead of starting an agent. Project entries can override or disable user-wide checks without replacing the whole table.
