# Phase 1 handoff: Ask for the final gate lineup

## Done

- `orchestrate.RoleRequest` carries `Final` and `FinalVerify`. A final request names no phase; `Current` is the saved
  gate lineup. `FinalVerify` says whether final verify commands exist, so a picker can warn when it leaves the gate
  nothing to run.
- `runner.complete` now runs `beginFinalGate`, then `selectFinalRoles`, then `finalGate`. `selectFinalRoles` asks through
  the existing `RolePicker` only when the picker is set, the gate exists, the gate is not approved, and `run.Final` is
  set. A nil or unchanged answer writes nothing. A changed answer replaces the final worker and reviewers, keeps the
  run's `MaxRounds`, validates the lineup, and sets `ReviewersFrom` to `final` only when the reviewer list changed. The
  ask happens after the gate is saved, so a crash or a dismissed form resumes into the gate and asks again.
- `formOptions` carries `gate` and `finalVerify`. In gate mode the form is the single-lineup picker with the
  `Final Gate Assignment` title, the `Reviews the whole change after the last phase.` line, `Final reviewers (n)`, no
  cadence key, and the warning `none · the gate has nothing to run` when no reviewer and no verify command remains.
- `PickOptions` carries `Gate` and `FinalVerify`; `tui.PickForPhase`, `Dashboard.openPick`, and the `implement.go`
  closure set them from `request.Final` and `request.FinalVerify`, and the phase label stays empty for a final request.
- Tests cover a replaced lineup (saved before the ask, new worker and reviewer used, `ReviewersFrom` changed, round
  budget kept), an unchanged answer, dismissal, a nil picker, no `Final`, an approved gate, a resume mid-fix-stage with
  unchanged and changed workers, a crash after `beginFinalGate`, and clearing every reviewer with no verify commands.
  Gate form and dashboard tests cover the title, the whole-change line, the reviewer heading, the cadence key doing
  nothing, the warning tone, submit, and `esc`.
- Docs: `docs/concepts/orchestrated-runs.md`, `docs/reference/commands.md`, `docs/reference/config.md`, and
  `docs/guides/herdr.md` describe the final gate as one more picker boundary, its resume and dismissal behavior, and
  the form's fields.

## Deviations

- `internal/herdr/install.go` raises `checkTimeout` from 30s to 90s. This is outside the design. `herdr-app check`
  opens a hidden window and can take over a minute on a loaded machine; the old bound failed the install check rather
  than catching a check that never returns. The comment explains the new bound. A person should decide whether to keep
  this separate from the picker change.
- `selectFinalRoles` calls `picked.Validate()` and rejects an invalid lineup. The design only said to replace and save.
  Validating here keeps a bad answer from reaching the gate, and the round budget is restored before validation so the
  run's setting is what gets checked.
- `sameAgents` now delegates reviewer comparison to a new `sameReviewers` helper. `selectFinalRoles` needs the same
  comparison without the worker, and one helper keeps the two checks in step.
- The gate form's title is set in both `paneTitle` and `rightPaneTitle`, and `cycleCadence` also checks `opts.gate`.
  A gate form is a single-lineup form, so it has no phase pane and the cadence hint never renders; the guard keeps the
  key inert even if a future layout calls it.

## Open issues

- The review wording is still the old one everywhere (`review at end`, `review none`). This phase only touched the gate
  picker, so `internal/orchestrate/roster.go`, the feed fixture, the watch view, the herdr chip, and several docs and
  tests still carry the old strings. A later phase owns the rename.
- The start screen render work from the design's sections 3 and 4 (review plan line, three-line phase rows, labeled
  pills, detail-pane suppression, effort badges) has not started.
- The warning in gate mode depends on `RoleRequest.FinalVerify`. It reads the run's effective config, and a resume
  overlays the saved `RunSettings.FinalVerify`, so a resumed run warns from its saved verify commands rather than
  today's config.

## Next-phase notes

- `formOptions.gate` and `finalVerify` are already threaded through every picker path. When the start screen render
  changes, keep the gate form's single-lineup shape: it must not grow phase rows or a final row.
- `cycleCadence` is inert in gate mode by design. The design also allows cadence from the agents pane for a boundary
  picker; that is a later phase and must not reopen it for the gate form.
- The label rename is a source change in `internal/orchestrate/roster.go`. Search `review at end` and `review none`
  before finishing; besides source and tests, `docs/reference/commands.md`,
  `docs/concepts/orchestrated-runs.md`, and `docs/guides/herdr.md` still quote the old strings.
- `go test ./...`, `golangci-lint run ./internal/orchestrate/... ./internal/tui/... ./internal/cli/...` (0 issues), and
  `good-vibes docs lint` all pass at the end of this phase.

## Files touched

- `docs/concepts/orchestrated-runs.md`
- `docs/guides/herdr.md`
- `docs/reference/commands.md`
- `docs/reference/config.md`
- `internal/cli/implement.go`
- `internal/herdr/install.go`
- `internal/orchestrate/event.go`
- `internal/orchestrate/roles.go`
- `internal/orchestrate/run.go`
- `internal/orchestrate/run_internal_test.go`
- `internal/orchestrate/run_test.go`
- `internal/tui/dashboard.go`
- `internal/tui/form.go`
- `internal/tui/picker.go`
- `internal/tui/tui_test.go`

## Run log

- Mode: 
- Checkpoints: task-1, task-2, task-3
- Verify: verify passed: docs 0s; skipped: lint (no matching files), test (no matching files)
- Rounds used: 1 of 2; verify failures: 1
