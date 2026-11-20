# Phase 2: Phase 2: The start plan

## Done

### Task 2: Add the characterization test for the `--print` output and the `Preview` options across the fixture matrix in Verification. Then add `orchestrate.PlanStart`, `StartPlan.Default`, `StartChoice`, and `RunProfile` with one shared effort-to-profile lookup. Switch `chooseStart`, `withRunProfile`, and the no-screen path to them, build `tui` options from the plan, and delete `startChoices`, `effortChoice`, `effortRoster`, `mappedProfile`, `runProfile`, `defaultSelection`, and `finalPlanner` from `cli`. Add table tests for `PlanStart`. Add the "Start plan" term to `GLOSSARY.md` next to "Resume plan"

- Added `TestStartPlanCharacterization` in `internal/cli/start_plan_characterization_test.go` covering the `--print`
  output and `Preview` `PickOptions` across the Verification fixture matrix.
- Added `orchestrate.PlanStart`, `StartPlan.Default`, `StartChoice`, `StartChoice.PlanFinal`, and `RunProfile` in
  `internal/orchestrate/startplan.go` with one shared `effortProfile` lookup.
- Switched `chooseStart`, `withRunProfile`, `printRunPlan`, and the no-screen path in `internal/cli/implement.go` to
  `PlanStart`, `Default`, and `RunProfile`, building `tui.StyleChoice` and `tui.PickOptions` via `startStyleChoices`,
  and deleted `startChoices`, `effortChoice`, `effortRoster`, `mappedProfile`, `runProfile`, `defaultSelection`, and
  `finalPlanner` from `cli`.
- Added table tests for `RunProfile` and `PlanStart` in `internal/orchestrate/startplan_test.go` and updated
  `internal/cli/implement_internal_test.go` to call the `orchestrate` functions.
- Added the `Start plan` term to `GLOSSARY.md` next to `Resume plan`.

### Task 3: Make `printRunPlan` render `PlanStart` through `Default()`, with the shared roster fill-in in place of the hand fill. Drop the dead `ResolveRoles` fallback in `runOrchestrated`. The characterization test passes unchanged

- Added `orchestrate.FillRoster` and `StartChoice.FillRoster` in `internal/orchestrate/startplan.go` to fill missing
  phases from `Roles` while preserving prefilled entries, and added `TestFillRoster` in
  `internal/orchestrate/startplan_test.go`.
- Switched `printRunPlan` in `internal/cli/implement.go` to use `choice.FillRoster(brief.Phases)` instead of its hand
  roster fill, and switched `rebuildRoster` in `internal/tui/form.go` to `orchestrate.FillRoster`.
- Dropped the dead `orchestrate.ResolveRoles` fallback in `runOrchestrated` in `internal/cli/implement.go`, requiring a
  non-nil `selection` with either a resume `Plan` or non-empty `Roles.Worker.Harness`.
- Verified `TestStartPlanCharacterization` and all tests in `internal/orchestrate`, `internal/cli`, and `internal/tui`
  pass alongside `golangci-lint` with 0 issues.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

`StartChoice.PlanFinal` currently bridges to `tui.StyleChoice.FinalPlan` while `tui` still owns the edit rules; Phase 3
can replace `StyleChoice.FinalPlan` and `printRunPlan`'s hand roster fill with `orchestrate.Draft`.

### Task 3

`orchestrate.NewDraft` in Phase 3 can reuse `StartChoice.FillRoster` for initial roster population, and
`tui.roleForm.rebuildRoster` can be removed once the form holds a `Draft`.

## Files touched

- `GLOSSARY.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/orchestrate/startplan.go`
- `internal/orchestrate/startplan_test.go`
- `internal/tui/form.go`

## Run log

- Mode:
- Checkpoints: task-2, task-3
- Verify: verify passed: lint 7.6s, test 1m4s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
