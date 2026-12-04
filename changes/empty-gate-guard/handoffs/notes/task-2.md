## Done

- Added `PreparedStart.Gate`, set from `GateChecksProblem(in.Config)`.
- `printRunPlan` writes `blocked: <remedy>` after the final plan lines when the gate would refuse a new run.
- The start screen renders the gate warning with `⛔` under the Review line, before pair warnings, for every non-single choice.
- Added `PickOptions.GateWarning` and `formOptions.gateWarning` to carry the warning to the form.
- Added tests: `PrepareStart` gate cases, start-plan characterization with the gate on, and form rendering for orchestrated, profile, and single choices. Step 5 of `docs/guides/getting-started.md` now names the refusal and `gv-configure`.

## Deviations

- Reused `PickOptions.Gate` could not hold the warning because it already means "edit the final gate"; added `GateWarning` instead.
- The start-plan characterization test turns the gate back on with `h.env`, because the shared CLI harness defaults `require_checks` off for run fixtures.

## Open issues

- The start screen evaluates the gate against the base config, not the selected profile. A profile that adds checks can still show `⛔` until `Start` evaluates the final config. This matches the design's stated risk.
- The blocked line is printed only for new runs; resume output and resume print stay unchanged.

## Next-phase notes

- None; this is the last task in the phase.

## Commit

feat: show blocked gate in plan and screen

A person could only learn that a new run had no project checks after the start refused it. Name the remedy in `--print` and on the start screen so they can add a check before launching anything.
