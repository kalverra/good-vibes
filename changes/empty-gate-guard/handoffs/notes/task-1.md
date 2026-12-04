## Done

- Added `implement.require_checks` (default `true`) to `ImplementConfig`, `ProfileConfig`, and `defaults.toml`.
- Added `orchestrate.GateChecksProblem` and a `project checks` built-in check that `Start` runs for new runs only, before the recipe checks.
- Added config and orchestrate tests, including refusal with no run record, claim, or worktree, a combined configured pre-check failure, and resume/opt-out success.
- Set `require_checks = false` in the shared orchestrate fixture and the CLI test harness environment.
- Added the `project checks` row to the built-in check table in `docs/concepts/orchestrated-runs.md` and regenerated the key row in `docs/reference/config.md`.

## Deviations

- The built-in check table had been trimmed from `docs/concepts/orchestrated-runs.md`; restored a compact table with the existing checks and the new row.
- Added `RequireChecks` to `ProfileConfig` as well as `ImplementConfig`, because the design promises a profile can set it.

## Open issues

- `--print` and the start screen do not show the refusal yet; phase 2 adds `PreparedStart.Gate`, the `blocked:` line, and the TUI rendering.
- The CLI test harness now injects `GOOD_VIBES_IMPLEMENT__REQUIRE_CHECKS=false` before any test-specific environment, so a default-on test can override it in `h.env`.

## Next-phase notes

- Reuse `GateChecksProblem` for `PreparedStart.Gate`; it already returns nil for either gate having a check or `require_checks = false`.
- Keep the start-screen and `--print` tests explicit about the default-on case, since both shared test helpers now turn the gate off.

## Commit

feat(orchestrate): refuse runs without checks

An orchestrated run could start with no project checks and report a verify pass it never earned. Refuse a new run unless either gate has a check, while leaving resumes and an explicit opt-out alone.
