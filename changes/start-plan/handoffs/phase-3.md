# Phase 3: Phase 3: Edits go through a draft

## Done

### Task 4: Add `orchestrate.Draft` with `NewDraft`, `SetPhase`, `SetAll`, `SetFinal`, `SetTeams`, `Lineup`, and `Result` for new runs, carrying the `initRoster`, `rebuildRoster`, `storePhase`, `applyRunEdit`, `applyToAll`, `recomputeFinalAfterEdit`, and `submit` validation rules, with table tests for each branch. Switch the start screen to hold a draft, replace `tui.StyleChoice` and its `FinalPlan` closure with `PickOptions.Start`, and move planning assertions from `tui_test.go` to draft tests or `Selection` checks

- Added `orchestrate.Draft` and `DraftResult` in `internal/orchestrate/draft.go` with `NewDraft`, `SetPhase`, `SetAll`,
  `SetFinal`, `SetTeams`, `Lineup`, `Roster`, `Final`, and `Result` for new runs, carrying `initRoster`, `storePhase`,
  `applyRunEdit`, `applyToAll`, `recomputeFinalAfterEdit`, and `submit` validation rules.
- Added table tests in `internal/orchestrate/draft_test.go` covering `initRoster`, `SetPhase`, `SetAll`, `SetFinal`,
  `SetTeams`, `recomputeFinalAfterEdit`, and `Result` validation errors.
- Replaced `tui.StyleChoice` and its `FinalPlan` closure with `PickOptions.Start` (`*orchestrate.StartPlan`), switched
  `tui.roleForm` to hold an `orchestrate.Draft` for new runs, and updated `cli.chooseStart` and `cli.chooseResume` to
  pass `Start`.
- Updated `internal/tui/tui_test.go`, `internal/tui/model_display_test.go`, and `internal/cli` tests for
  `PickOptions.Start`, moving new-run planning assertions to `orchestrate.Draft` tests or `View()` / `Selection` checks.

### Task 5: Add `ResumeDraft` with the `recomputeResumeFinal` rule. Share one "last phase with tasks" lookup between `resumeFinal` and the draft, and delete the form's `lastApplicableLineup`. Switch the resume preview to the draft, with tests for the saved, following, and pinned gate cases. Amend the "Entry and flow" and "Orchestration and adapters" sections of `ARCHITECTURE.md`: `orchestrate` owns the start plan and the resume plan, and `tui` renders and edits a draft it does not compute

- Added `orchestrate.ResumeDraft` and `recomputeResumeFinal` in `internal/orchestrate/draft.go`, keeping a resumed final
  gate as saved until a run-wide edit and following or pinning it according to `ReviewersFrom`, `finalWorkerFromRun`,
  and `finalWorkerEdited`.
- Extracted `lastTaskPhase(phases []change.Phase)` in `internal/orchestrate/run.go` so `lastPhaseWithTasks` (used by
  `resumeFinal`) and `Draft.lastApplicableLineup` share one "last phase with tasks" lookup.
- Switched `tui.roleForm` resume previews (`opts.plan != nil`) to `orchestrate.ResumeDraft`, and deleted
  `lastApplicableLineup`, `recomputeResumeFinal`, `recomputeFinalAfterEdit`, `initRoster`, `initFinal`,
  `finalWorkerEdited`, `finalWorkerFromRun`, and the non-draft roster/final fallback paths from `internal/tui/form.go`.
- Added `TestResumeDraftGateAndEdits` in `internal/orchestrate/draft_test.go` covering saved, following,
  trailing-empty-phase, pinned, and legacy-no-roster resume cases, and updated `internal/tui/tui_test.go`.
- Amended the "Entry and flow" and "Orchestration and adapters" sections of `ARCHITECTURE.md` to state that
  `orchestrate` owns the start plan and the resume plan, and `tui` renders and edits a draft it does not compute.

## Deviations

### Task 4

- Added an unexported `canPlanFinal` flag on `orchestrate.StartChoice` (set by `PlanStart` for `StyleOrchestrated`) so
  `Draft` replans the final gate when the choice came from `PlanStart`, while direct `StartChoice` struct literals in
  tests without config keep their fixed `Final` field.
- Kept `NewDraft` returning a value `Draft` and used pointer receivers on all `Draft` methods to satisfy `recvcheck`.

## Open issues

None.

## Next-phase notes

### Task 4

- Task 5 can add `ResumeDraft` to `internal/orchestrate/draft.go` and remove the remaining non-draft `initRoster`,
  `recomputeFinalAfterEdit`, `recomputeResumeFinal`, `lastApplicableLineup`, `storePhase`, `applyRunEdit`, and
  `applyToAll` fallback paths from `internal/tui/form.go`.

### Task 5

- All draft edit paths (new run and resume) now live in `orchestrate.Draft`; remaining boundary pickers
  (`opts.plan == nil && opts.start == nil`) edit a single `Roles` value directly.

## Files touched

- `ARCHITECTURE.md`
- `internal/cli/implement.go`
- `internal/cli/implement_internal_test.go`
- `internal/cli/implement_test.go`
- `internal/cli/start_plan_characterization_test.go`
- `internal/orchestrate/draft.go`
- `internal/orchestrate/draft_test.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/startplan.go`
- `internal/tui/form.go`
- `internal/tui/model_display_test.go`
- `internal/tui/picker.go`
- `internal/tui/preview.go`
- `internal/tui/tui_test.go`

## Run log

- Mode:
- Checkpoints: task-4, task-5
- Verify: verify passed: lint 6.3s, test 1m8.2s; skipped: mod (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
