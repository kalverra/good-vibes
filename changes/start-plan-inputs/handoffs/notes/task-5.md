# Task 5: Resume position in the run

## Done

- Added `orchestrate.ResumePosition`, the `ResumeStageFinalGate` and `ResumeStageIntegration` constants, and
  `(*Run).Position()`, which decodes the saved gate, integration group, or task round.
- Replaced `LoadResumePlan` with `LoadResume`, returning one `Resume` value that carries the run, its plan, and its
  position.
- Aliased `tui.StageFinalGate` and `tui.StageIntegration` to the `orchestrate` constants.
- Replaced `cli.resumePosition` and `runPosition` with `positionLabel(run, pos)`. `chooseResume` and the `--print`
  resume branch each make one `LoadResume` call.
- Added a `TestRunPosition` table over the gate, approved-gate, integration, landed-group, task, and nil-run states.
  Resume print tests and `TestStartPlanCharacterization` pass unedited.

## Deviations

None.

## Open issues

- `Run.Position` does not carry the phase and task, so `positionLabel` still reads `run.Phase`, `run.Task`, and
  `run.Round` for the task form. The design has `positionLabel` take both values for this reason.

## Next-phase notes

- `orchestrate.LoadResume` is now the only resume loader. Any new caller takes the `Resume` value rather than a
  `(run, plan)` pair.
- The `--print` resume branch keeps its exact wording through `positionLabel`: `final gate (fix) round 3`,
  `integration (api) round 2`, and `phase P task T round R`. Phase 4's characterization shrink should leave these
  assertions in place.
- `tui.ResumeInfo.Stage` still compares the same strings, now aliases of the `orchestrate` constants, so `form.go` and
  the resume preview did not change.

## Commit

Move resume position into the run

The run record already owned the gate, group, and round fields a resume reads. Decoding them in one `Run.Position` lets
the preview and `--print` share a single `LoadResume` value instead of two adapters in `cli`.
