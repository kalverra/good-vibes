## Done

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

## Deviations

None.

## Open issues

None.

## Next-phase notes

`StartChoice.PlanFinal` currently bridges to `tui.StyleChoice.FinalPlan` while `tui` still owns the edit rules; Phase 3
can replace `StyleChoice.FinalPlan` and `printRunPlan`'s hand roster fill with `orchestrate.Draft`.
