# Task 2 note: draft the close-out in the run

## Done

- Added `implement.closeout.draft` (default `true`) and `implement.closeout.worker`, plus `implement.prompts.closeout`,
  to the config schema, embedded defaults, init config template, and its golden. Regenerated
  `docs/reference/config.md` so the generated key table stays current.
- Added `CloseoutState` (`Worker`, `Status`, `Reason`, `Usage`) to the run record. A new run resolves the turn's worker
  at start (config, then the final gate's worker, then the last phase's) and saves it as `pending`. A resume keeps the
  saved state, and a run with no field never drafts.
- Added `internal/change/closeout_guide.md`, embedded as `change.CloseoutGuide`. The close skill contains it today, and
  a test fails if that drifts.
- Added `internal/orchestrate/prompts/closeout.md` (overridable with `implement.prompts.closeout`). It carries the
  proposal, trimmed design, every phase handoff, the final reviewers' `Intent`/`Good` notes, the output path, and the
  guide.
- `complete` now runs `draftCloseout` between `finalGate` and `writeRunSummary`. The turn switches to a one-worker
  lineup, starts a fresh session, writes `changes/<slug>/closeout.md` with `draft: true`, keeps that file while undoing
  any other tree edit, validates the four sections, folds the file into the last checkpoint, and saves `drafted`.
  `StepCloseout` is the step and `runview` treats it like the final turns (it marks no task).

## Deviations

- The step also keeps an existing non-draft `closeout.md` and replaces a leftover draft. That behavior is in the
  design's marker section and the phase's verification list, and it belongs to the file's marker semantics, so it landed
  here rather than being re-implemented next turn.
- Failure handling is still the plain error path: a turn error stops the run, and a missing or invalid file returns an
  error. The soft `failed` state, repair turn, rollup, summary line, and `done` refusal are left to the next tasks. The
  state type already carries `Status`/`Reason`/`Usage`, so those tasks do not need a schema change.
- The worker falls back to the last phase's worker when the run has no final gate (no final verify and no final
  reviewers), since there is no final worker to inherit.

## Open issues

- `draftCloseout` records usage after `workerAttempt` returns, but a turn error saves the stopped run inside `runWorker`
  before that add. On a stop mid-turn the first turn's spend is lost to the rollup. The resume task should close the
  window on the stop path, as the design's resume risk says.

## Next-phase notes

- `CloseoutState` is already saved at run start with `pending`; the resume task should treat `pending` as resumable, set
  `failed` with `Reason` for turn errors/timeouts/missing files, and add one repair turn in the same session before
  failing. `CloseoutState.Usage` is the home for the rollup's run-only spend.
- `change.CloseoutIsDraft` and `change.CloseoutSections` are the parsers for the marker and the four sections. The `done`
  refusal belongs beside `closeoutSections` in `PlanDone`, joined to the accumulated problems.
- `TestRunDraftsCloseout` covers the happy path, fold, marker, prompt data, and saved usage.
  `TestRunCloseoutGuardKeepsOnlyTheDraft` covers the tree guard, `TestRunCloseoutWorkerInheritsFinalGate` covers the
  worker fallback, and `TestCloseoutPromptNamesEveryPhase` pins the handoff sections. The fake harness writes a valid
  draft when `StepCloseout` runs; `newRunProjectWithDesign` turns drafting off for unrelated loop tests.
- The `close` skill still has its own copy of the guide text; the skill task changes the wording, so keep
  `change.CloseoutGuide` a verbatim substring when editing it.

## Files touched

- `GLOSSARY.md`
- `docs/reference/config.md`
- `internal/change/closeout.go`
- `internal/change/closeout_guide.md`
- `internal/change/closeout_test.go`
- `internal/cli/implement_test.go`
- `internal/config/config.go`
- `internal/config/config_test.go`
- `internal/config/defaults.toml`
- `internal/gitx/worktree.go`
- `internal/orchestrate/closeout.go`
- `internal/orchestrate/closeout_test.go`
- `internal/orchestrate/prompt_templates.go`
- `internal/orchestrate/prompts/closeout.md`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_test.go`
- `internal/orchestrate/state.go`
- `internal/orchestrate/step.go`
- `internal/runview/runview.go`
- `internal/runview/runview_test.go`
- `internal/templates/files/config.toml`
- `internal/templates/templates_test.go`
- `internal/templates/testdata/golden/config.toml`
