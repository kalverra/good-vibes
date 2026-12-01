# Phase 3: Phase 3: Resume position in the run

## Done

### Task 5: Add `orchestrate.ResumePosition`, the stage constants, `Run.Position`, `Resume`, and `LoadResume` in place of `LoadResumePlan`, with a table test over gate, integration, and task states. Alias `tui.StageFinalGate` and `tui.StageIntegration` to the new constants. Replace `cli.resumePosition` with `positionLabel`, and make `chooseResume` and the print branch each make one `LoadResume` call. Resume print tests and the characterization test pass unedited.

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

### Task 5

- `Run.Position` does not carry the phase and task, so `positionLabel` still reads `run.Phase`, `run.Task`, and
  `run.Round` for the task form. The design has `positionLabel` take both values for this reason.

## Next-phase notes

### Task 5

- `orchestrate.LoadResume` is now the only resume loader. Any new caller takes the `Resume` value rather than a
  `(run, plan)` pair.
- The `--print` resume branch keeps its exact wording through `positionLabel`: `final gate (fix) round 3`,
  `integration (api) round 2`, and `phase P task T round R`. Phase 4's characterization shrink should leave these
  assertions in place.
- `tui.ResumeInfo.Stage` still compares the same strings, now aliases of the `orchestrate` constants, so `form.go` and
  the resume preview did not change.

## Files touched

- `internal/cli/implement.go`
- `internal/orchestrate/resume.go`
- `internal/orchestrate/resume_test.go`
- `internal/orchestrate/run_test.go`
- `internal/tui/preview.go`

## Run log

- Mode: 
- Checkpoints: task-5
- Verify: verify passed: lint 8.5s, test 1m12.4s, tidy 0s; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
