# Phase 2: Phase 2: Point the proposal check and close plan at the record

## Done

### Task 2: Make the proposal area check in `check` and `CheckArea` in the close plan call `docs.AreaProblem`, the close plan appending `; --force skips this check`; assert the same sentence in `check_test.go` and `done_test.go`.

- `check` now reports the proposal's area problem through `docs.AreaProblem`, so its line reads `area: no area; set one of …` or `area: area "x" is not declared; set one of …`.
- `PlanDone`'s `CheckArea` uses the same sentence and appends `; --force skips this check`.
- `check_test.go` and `done_test.go` assert those exact sentences, including the close plan's skip note.

### Task 3: Remove `change.DateLayout` and `change.ValidDate`; use `docs.DateLayout` and `docs.ValidDate` in `check`, `change/done.go`, `cli/change_cmds.go`, and the templates comment, and `docs.DecisionType` in `change/provenance.go` and `closing/prepare.go`.

- Removed `change.DateLayout` and `change.ValidDate` from `change/proposal.go`.
- `check` now reads `docs.ValidDate` and `docs.DateLayout`; `change/done.go`, `cli/change_cmds.go`, and the
  `templates.Data.Date` comment use `docs.DateLayout`.
- `change/provenance.go` compares the doc type against `docs.DecisionType` in both the `buildsOnIDs` map and the
  living-doc filter.
- `closing/prepare.go` builds its missing-decision-type error with `docs.DecisionType`, so the message text stays the
  same.

## Deviations

None.

## Open issues

None.

## Next-phase notes

### Task 2

- `done.go` no longer imports `slices`, and `planDone`'s area block is a single `AreaProblem` call guarded by `Skips[CheckArea]`.
- `areaops.requireDeclaredArea` still owns the `docs area` command's own error text, as task 1 noted.

### Task 3

- `cli/change_cmds.go` now imports `docs`.
- `cli/docs_cmds.go` still parses dates with `time.Parse(docs.DateLayout, ...)` in `parseSince` and `closedOnOrAfter`;
  Phase 3 should move those onto `docs.ParseDate`.
- `cli/done.go` still repeats the `no "decision" doc type ...` text as a literal. Task 3 named only
  `closing/prepare.go`, so it is untouched.

## Files touched

- `internal/change/done.go`
- `internal/change/done_test.go`
- `internal/change/proposal.go`
- `internal/change/provenance.go`
- `internal/check/check.go`
- `internal/check/check_test.go`
- `internal/cli/change_cmds.go`
- `internal/closing/prepare.go`
- `internal/templates/templates.go`

## Run log

- Mode: 
- Checkpoints: task-2, task-3
- Verify: verify passed: lint 9.3s, test 1m16.3s, tidy 0s; skipped: markdown (no matching files), mod (no matching files), actionlint (no matching files), docs (no matching files)
- Rounds used: 1 of 2; verify failures: 0
