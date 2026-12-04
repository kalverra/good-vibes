# Phase 1: Phase 1: Refuse a new orchestrated run with no project checks

## Done

### Task 1: Add `implement.require_checks` (default `true`) to config and `defaults.toml`, add `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs before the recipe checks for new runs only, with tests. Set `require_checks = false` in the shared test config helper where fixtures start runs without checks. Add the row to the built-in check table in `docs/concepts/orchestrated-runs.md` and the key to `docs/reference/config.md`.

- Added `implement.require_checks` (default `true`) to `ImplementConfig`, `ProfileConfig`, and `defaults.toml`.
- Added `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs for new runs only, before the recipe checks.
- Added config and orchestrate tests, including refusal with no run record, claim, or worktree, a combined configured pre-check failure, and resume/opt-out success.
- Set `require_checks = false` in the shared orchestrate fixture and the CLI test harness environment.
- Added the `project checks` row to the built-in check table in `docs/concepts/orchestrated-runs.md` and regenerated the key row in `docs/reference/config.md`.

### Task 2: Add `PreparedStart.Gate`, print it as a `blocked:` line in `printRunPlan`, and render it on the start screen for orchestrated and profile choices, with characterization and form tests. Mention the refusal and `gv-configure` in step 5 of `docs/guides/getting-started.md`.

- Added `PreparedStart.Gate`, set from `GateChecksProblem(in.Config)`.
- `printRunPlan` writes `blocked: <remedy>` after the final plan lines when the gate would refuse a new run.
- The start screen renders the gate warning with `⛔` under the Review line, before pair warnings, for every non-single choice.
- Added `PickOptions.GateWarning` and `formOptions.gateWarning` to carry the warning to the form.
- Added tests: `PrepareStart` gate cases, start-plan characterization with the gate on, and form rendering for orchestrated, profile, and single choices. Step 5 of `docs/guides/getting-started.md` now names the refusal and `gv-configure`.

## Deviations

### Task 1

- The built-in check table had been trimmed from `docs/concepts/orchestrated-runs.md`; restored a compact table with the existing checks and the new row.
- Added `RequireChecks` to `ProfileConfig` as well as `ImplementConfig`, because the design promises a profile can set it.

### Task 2

- Reused `PickOptions.Gate` could not hold the warning because it already means "edit the final gate"; added `GateWarning` instead.
- The start-plan characterization test turns the gate back on with `h.env`, because the shared CLI harness defaults `require_checks` off for run fixtures.

## Open issues

### Task 1

- `--print` and the start screen do not show the refusal yet; phase 2 adds `PreparedStart.Gate`, the `blocked:` line, and the TUI rendering.
- The CLI test harness now injects `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false` before any test-specific environment, so a default-on test can override it in `h.env`.

### Task 2

- The start screen evaluates the gate against the base config, not the selected profile. A profile that adds checks can still show `⛔` until `Start` evaluates the final config. This matches the design's stated risk.
- The blocked line is printed only for new runs; resume output and resume print stay unchanged.

## Next-phase notes

### Task 1

- Reuse `GateChecksProblem` for `PreparedStart.Gate`; it already returns nil for either gate having a check or `require_checks = false`.
- Keep the start-screen and `--print` tests explicit about the default-on case, since both shared test helpers now turn the gate off.

### Task 2

- None; this is the last task in the phase.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/decisions/docs/docs-for-their-readers.md`
- `docs/guides/getting-started.md`
- `docs/llms.txt`
- `docs/reference/config.md`
- `internal/cli/cli_test.go`
- `internal/cli/implement.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/orchestrate/autoclose_test.go`
- `internal/orchestrate/gatecheck.go`
- `internal/orchestrate/gatecheck_test.go`
- `internal/orchestrate/prepare_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/startplan.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2
- Verify: verify passed: gv-fix 600ms, lint 7.8s, markdown 0s, test 32.7s, test-runs 2m7.8s, tidy 0s, docs 300ms; skipped: mod (no matching files), actionlint (no matching files)
- Rounds used: 1 of 2; verify failures: 0
