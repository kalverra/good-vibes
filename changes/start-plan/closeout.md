# Close-out

## Consequences

- New-run setup (`PlanStart`, `StartPlan.Default`, `RunProfile`, `FillRoster`) and start/resume edit rules (`Draft`,
  `ResumeDraft`) now live in `internal/orchestrate`. The start screen, `--no-pick`, `--print`, and resume preview share
  one source of truth.
- `internal/cli/implement.go` and `internal/tui/form.go` are thinner: `cli` parses flags, loads config/profiles, and
  prints, while `tui` renders and sends edits through `Draft`.
- Round budgets come only from config, options, or the selected style; `tui.Pick` rejects `MaxRounds < 1` up front
  instead of falling back to `3`.
- Planning and edit-precedence rules are tested as plain values in `internal/orchestrate/startplan_test.go` and
  `internal/orchestrate/draft_test.go`, backed by `TestStartPlanCharacterization` in
  `internal/cli/start_plan_characterization_test.go`.

## Alternatives considered

- **Keep planning in `cli` and pass the result to `tui`**: rejected because `tui` still needs fill-in and final-gate
  replanning on every interactive edit, which would leave the rules split.
- **Extract a separate planning package**: rejected because the start plan uses `orchestrate`'s role, roster, and
  final-gate types and sits naturally beside `PlanResume`.

## Implementation notes

- `StartChoice` carries an unexported `canPlanFinal` flag (set by `PlanStart` for `StyleOrchestrated`) so `Draft`
  replans the final gate for planned choices while direct `StartChoice` struct literals in tests keep their fixed
  `Final` field.
- `NewDraft` returns a value `Draft` with pointer receivers on all mutating/query methods to satisfy `recvcheck`.
- `final-fix` also landed small follow-up adjustments in `internal/orchestrate/draft.go` and `internal/tui/form.go`
  after `task-5`.
- Because `start-plan` amended `ARCHITECTURE.md` without `accepted_by`/`accepted_at` set initially, `highLevelIssues`
  blocked the final gate until the proposal was accepted; `final-review-1` approved with 0 issues and all `final_verify`
  checks passed.

## Follow-ups

- None.
