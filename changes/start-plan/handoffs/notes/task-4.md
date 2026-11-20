## Done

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

## Deviations

- Added an unexported `canPlanFinal` flag on `orchestrate.StartChoice` (set by `PlanStart` for `StyleOrchestrated`) so
  `Draft` replans the final gate when the choice came from `PlanStart`, while direct `StartChoice` struct literals in
  tests without config keep their fixed `Final` field.
- Kept `NewDraft` returning a value `Draft` and used pointer receivers on all `Draft` methods to satisfy `recvcheck`.

## Open issues

None.

## Next-phase notes

- Task 5 can add `ResumeDraft` to `internal/orchestrate/draft.go` and remove the remaining non-draft `initRoster`,
  `recomputeFinalAfterEdit`, `recomputeResumeFinal`, `lastApplicableLineup`, `storePhase`, `applyRunEdit`, and
  `applyToAll` fallback paths from `internal/tui/form.go`.

## Commit

Move new-run start screen edits into orchestrate.Draft

Keeping roster initialization, edit precedence, final gate replanning, and validation inside orchestrate.Draft removes
duplicate planning rules and closures from the TUI form. Both the TUI start screen and non-interactive callers now share
one source of truth for new-run setup.
